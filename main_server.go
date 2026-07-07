package main

import (
	"os"
	"context"
	"time"
	"fmt"
	"log"
	"io"
	"database/sql"
	"net/http"
	"html/template"
	"strconv"
	"strings"
	"runtime/debug"
	"tu/db"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"github.com/alexedwards/scs/v2"
	"github.com/alexedwards/scs/sqlite3store"
	"tu/utils"
	"tu/utils/youtube"
	"tu/utils/stripe"
	"encoding/base64"
	"encoding/json"
	"google.golang.org/api/idtoken"
	"gopkg.in/gomail.v2"
	"bytes"
)

type Session struct {
	UserId   int
	LoggedIn bool
	Role     string
	AccountBalance int
}

type PageData struct {
	Session      Session
	Announcement db.Announcement
	Content      any
}

type HttpError struct {
	HttpCode string
	Message  string
}

func forumReturnUrl(referrerUrl string) string {
	returnUrl := "/forum"

	if len(referrerUrl) > 1 && strings.Contains(referrerUrl, "forum") {
		splitOnParams := strings.Split(referrerUrl, "?")

		if len(splitOnParams) == 2 {
			returnUrl = returnUrl + "?" + splitOnParams[1]
		}
	} 

	return returnUrl
}

func frameTypePageMap() map[string]string {
	return map[string]string{
		db.Media:               "templates/media_frame.html",
		db.QuestionsAndAnswers: "templates/q_and_a_frame.html",
	}
}

func frameTypeFormMap() map[string]string {
	return map[string]string{
		db.Media:               "templates/lecture-builder/media-frame-form.html",
		db.QuestionsAndAnswers: "templates/null.html",
	}
}

func DeferredErrorTemplate(errs *[]error, code string, w http.ResponseWriter, s Session) {
	if len(*errs) < 1 {
		return
	}

	ExecuteErrorTemplate(code, w, s)
}

func ExecuteErrorTemplate(code string, w http.ResponseWriter, s Session) {
	w.Header().Set("HX-Retarget", "body")
	w.Header().Set("HX-Reswap", "innerHTML")

	t := ConstructTemplate("templates/http_error.html")
	httpError := HttpError{}
	httpError.HttpCode = code

	switch code {
	case "500":
		httpError.Message = "Why did you break it?"
	case "404":
		httpError.Message = "Damn bro, we couldn't find what you were looking for"
	case "403":
		httpError.Message = "You shouldn't be looking here - not enough permissions"
	default:
		log.Printf("Unknown HTTP error: %v", code)
	}

	ExecuteTemplate(t, w, httpError, s)
}

func ConstructTemplate(t string) template.Template {
	templ, err := template.ParseFiles("templates/index.html", "templates/navbar.html", "templates/announcements/announcement.html", t)

	if err != nil {
		log.Fatal(err)
	}

	return *templ
}


func InitLogging() *os.File {
	env := os.Getenv("ENV")

	if len(env) < 1 || env == DEV {
		return nil
	}

	fileName := os.Getenv("LOG_FILE_PATH")

	if len(fileName) < 1 {
		log.Fatal("LOG_FILE_PATH not set")
	}

	logFile, err := os.OpenFile(fileName, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0666)

	if err != nil {
		log.Fatalf("Failed to open log file: %v", err)
		return nil
	}

	// Write logs to both file and stderr so they appear in fly logs
	multiWriter := io.MultiWriter(logFile, os.Stderr)
	log.SetOutput(multiWriter)
	log.SetFlags(log.Ldate | log.Ltime | log.Lshortfile)

	return logFile
}

func closeLogging(logFile *os.File) {
	if logFile == nil {
		return
	}

	logFile.Close()
}

func ValidateEnvs() bool {
	requiredEnvs := make([]string, 0)
	requiredEnvs = append(requiredEnvs, "LOG_FILE_PATH")
	requiredEnvs = append(requiredEnvs, "HOST")
	requiredEnvs = append(requiredEnvs, "SYSTEM_EMAIL_ADDRESS")
	requiredEnvs = append(requiredEnvs, "SMTP_HOST")
	requiredEnvs = append(requiredEnvs, "SMTP_USERNAME")
	requiredEnvs = append(requiredEnvs, "SMTP_PASSWORD")

	result := true

	for i := 0; i < len(requiredEnvs); i++ {
		val := os.Getenv(requiredEnvs[i]);

		if len(val) < 1 {
			result = false
			log.Printf("Required ENV value %v not set\n", requiredEnvs[i])
		}
	}

	return result
}

func ExecuteTemplate(t template.Template, w http.ResponseWriter, Data any, s Session) {
	pageData := PageData{Content: Data}
	pageData.Session = s	

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	ann, err := db.GetNextAnnouncementForUserQuery(tx, s.UserId)

	if err != nil {
		log.Println(err)
		db.RollbackTransaction(err, tx)
		ExecuteErrorTemplate("500", w, s)
		return
	}

	db.CommitTransaction(tx)

	_, err = t.Parse("{{ define \"announcementText\" }}\n" + ann.AnnouncementText + "\n {{ end }}")

	if err != nil {
		log.Println(err)
		ExecuteErrorTemplate("500", w, s)
		return
	}

	pageData.Announcement = ann
	err = t.Execute(w, pageData)

	if err != nil {
		log.Println(err)
		ExecuteErrorTemplate("500", w, s)
		return
	}
}

func GenericRecovery(w http.ResponseWriter, s Session) {
	if r := recover(); r != nil {
		ExecuteErrorTemplate("500", w, s)
		log.Printf("Panic recovered: %v\n", r)
		log.Printf("Stack trace: %s\n", debug.Stack())
	}
}

func CoursesPage(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer utils.LogErrors("CoursesPage", &errs)
	defer DeferredErrorTemplate(&errs, "500", w, s)

	purchased, err := utils.ParseBoolPtr(r.URL.Query().Get("purchased"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	// The store/My views always carry ?purchased; default to My (owned) if absent.
	if purchased == nil {
		owned := true
		purchased = &owned
	}

	// Which catalog to show: "courses" (default) or "lectures".
	pageType := r.URL.Query().Get("type")

	if pageType != "lectures" {
		pageType = "courses"
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	cpo := db.CoursePageOptions{
		Purchased: *purchased,
		Type:      pageType,
	}

	if pageType == "lectures" {
		ls, err := db.GetLecturesForUserQuery(tx, s.UserId, *purchased)

		if err != nil {
			db.RollbackTransaction(err, tx)
			errs = append(errs, err)
			return
		}

		cpo.Lectures = ls
	} else {
		published := true

		cfo := db.CourseFilterOptions{
			Published: &published,
			Purchased: purchased,
			UserId:    s.UserId,
		}

		cs, err := db.GetCoursesQuery(tx, cfo)

		if err != nil {
			db.RollbackTransaction(err, tx)
			errs = append(errs, err)
			return
		}

		cpo.Courses = cs
	}

	db.CommitTransaction(tx)

	t := ConstructTemplate("templates/courses.html")
	_, err = t.ParseFiles(
		"templates/courses/course-card-content.html",
		"templates/courses/lecture-row.html",
	)

	if err != nil {
		errs = append(errs, err)
		return
	}

	ExecuteTemplate(t, w, cpo, s)
}

func CoursePage(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredErrorTemplate(&errs, "500", w, s)
	defer utils.LogErrors("CoursePage", &errs)

	id, err := strconv.Atoi(r.URL.Query().Get("id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	c, err := db.GetCourseQuery(tx, id, s.UserId)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	db.CommitTransaction(tx)

	if c.Id == 0 {
		ExecuteErrorTemplate("404", w, s)
		return
	}

	t := ConstructTemplate("templates/course.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	ExecuteTemplate(t, w, c, s)
}

func ForumPage(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredErrorTemplate(&errs, "500", w, s)
	defer utils.LogErrors("ForumPage", &errs)
	log.Println("🔥 HOT RELOAD TEST - ForumPage handler reached")

	qId, err := strconv.Atoi(r.URL.Query().Get("question-id"))

	if err != nil {
		qId = 0;
	}

	cId, err := strconv.Atoi(r.URL.Query().Get("course-id"))

	if err != nil {
		cId = 0;
	}

	perPage, err := strconv.Atoi(r.URL.Query().Get("per-page"))

	if err != nil {
		perPage = 5;
	}

	pageNum, err := strconv.Atoi(r.URL.Query().Get("page-num"))

	if err != nil {
		pageNum = 1;
	}

	threadType := r.URL.Query().Get("thread-type")

	if len(threadType) < 1 {
		threadType = db.THREAD_TYPE_COURSE 
	}

	tfo := db.ForumFilterOptions{
		QueryString: r.URL.Query().Get("query-string"),
		QuestionId: qId,
		CourseId: cId,
		UserId: s.UserId,
		SortBy: r.URL.Query().Get("sort-by"),
		ThreadType: threadType,
		PerPage: perPage,
		Page: pageNum,
		PrevPage: pageNum - 1,
		NextPage: pageNum + 1,
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	fo, err := db.GetForumOptions(tx, tfo)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	t := ConstructTemplate("templates/forum/forum.html")

	ExecuteTemplate(t, w, fo, s)

}

func FramePage(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredErrorTemplate(&errs, "500", w, s)
	defer utils.LogErrors("FramePage", &errs)

	qp := r.URL.Query()

	dir, err := strconv.Atoi(qp.Get("dir"))

	if err != nil {
		errs = append(errs, err)
	}

	frameId, err := strconv.Atoi(qp.Get("frame_id"))

	if err != nil {
		errs = append(errs, err)
	}

	lectureId, err := strconv.Atoi(qp.Get("lecture_id"))

	if err != nil {
		errs = append(errs, err)
	}

	userId := sessionManager.GetInt(r.Context(), "UserId")

	if userId == 0 {
		errs = append(errs, errors.New("userId is required but not present"))
	}

	courseId := qp.Get("course_id")

	if len(courseId) < 1 {
		errs = append(errs, errors.New("course_id is required but not present"))
	}

	if len(errs) > 0 {
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	f, err := db.GetNextFrame(tx, frameId, lectureId, dir, userId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	if f.Id == 0 {
		// A standalone lecture (bought on its own, no course context) has no course
		// page to return to, so send the user back to their lectures.
		dest := "course?id=" + courseId

		if courseId == "0" {
			dest = "courses?purchased=1&type=lectures"
		}

		http.Redirect(w, r, r.Header.Get("Host")+"/"+dest, http.StatusSeeOther)
		return
	}

	// A lecture is course-agnostic; carry the course context from the URL so the
	// navigation links and the "back to course" arrow point at the right course.
	f.CourseId, _ = strconv.Atoi(courseId)

	t := ConstructTemplate(frameTypePageMap()[f.Type])
	_, err = t.ParseFiles("templates/frame_navigation.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	ExecuteTemplate(t, w, f, s)
}

func ThreadPage(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredErrorTemplate(&errs, "500", w, s)
	defer utils.LogErrors("ThreadPage", &errs)

	threadId, err := strconv.Atoi(r.URL.Query().Get("thread_id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	to, err := db.GetThreadOptions(tx, threadId, s.UserId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	if to == nil {
		ExecuteErrorTemplate("404", w, s)
		return
	}

	referrerUrl := r.Header.Get("Referer")
	to.ReturnUrl = forumReturnUrl(referrerUrl)

	t := ConstructTemplate("templates/forum/thread.html")
	t.ParseFiles("templates/forum/post-form.html")

	ExecuteTemplate(t, w, to, s)
}

func LoginPage(w http.ResponseWriter, r *http.Request) {
	t := ConstructTemplate("templates/auth/login.html")

	w.Header().Set("HX-Refresh", "true")
	ExecuteTemplate(t, w, nil, Session{})
}

func CourseBuilderPage(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredErrorTemplate(&errs, "500", w, s)
	defer utils.LogErrors("CourseBulderPage", &errs)

	qp := r.URL.Query()

	courseId, err := strconv.Atoi(qp.Get("course_id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	options, err := db.GetCourseOptions(tx, s.UserId, s.Role, courseId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	t := ConstructTemplate("templates/course-builder/course-builder.html")

	_, err = t.ParseFiles(
		"templates/course-builder/course-builder-form.html",
		"templates/course-builder/lectures-panel.html",
	)

	if err != nil {
		errs = append(errs, err)
		return
	}

	ExecuteTemplate(t, w, options, s)
}

func CheckRoutePermissions(role string, path string) bool {
	namespace := strings.Split(path, "/")[1]

	switch role {
	case db.BasicRole:
		if namespace == db.ProfessorRole || namespace == db.AdminRole {
			return false
		} else {
			return true
		}
	case db.ProfessorRole:
		if namespace == db.AdminRole {
			return false
		} else {
			return true
		}
	case db.AdminRole:
		return true
	default:
		return false
	}
}

func pageHandler(h func(http.ResponseWriter, *http.Request, Session)) func(http.ResponseWriter, *http.Request, Session, *[]error) {
	return func(w http.ResponseWriter, r *http.Request, s Session, errs *[]error) {
		h(w, r, s)
	}
}

func GenericMiddleware(database *sql.DB, handler func(http.ResponseWriter, *http.Request, Session, *[]error)) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path

		log.Printf("Executing Path: %v\n", path)

		loggedIn := sessionManager.GetBool(r.Context(), "LoggedIn")
		role := sessionManager.GetString(r.Context(), "Role")
		userId := sessionManager.GetInt(r.Context(), "UserId")

		session := Session{LoggedIn: loggedIn, Role: role}

		defer GenericRecovery(w, session)

		if !session.LoggedIn || userId == 0 {
			LoginPage(w, r)
			return
		}

		tx, err := database.BeginTx(context.Background(), &sql.TxOptions{})

		if err != nil {
			log.Printf("Error starting transaction: %v\n", err)
			ExecuteErrorTemplate("500", w, session)
			return
		}

		defer func() { _ = tx.Rollback() }()

		accountBalance, err := db.GetAccountBalanceQuery(tx, userId)

		if err != nil {
			db.RollbackTransaction(err, tx)
			log.Printf("Error getting account balance: %v\n", err)
			ExecuteErrorTemplate("500", w, session)
			return
		}

		db.CommitTransaction(tx)

		session.AccountBalance = accountBalance
		session.UserId = userId

		passed := CheckRoutePermissions(session.Role, path)

		if passed {
			errs := make([]error, 0)
			defer utils.LogErrorsV2(&errs)
			handler(w, r, session, &errs)
		} else {
			ExecuteErrorTemplate("403", w, session)
		}
	}
}

func CreateThread(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredErrorTemplate(&errs, "500", w, s)
	defer utils.LogErrors("CreateThread", &errs)

	frameId, err := strconv.Atoi(r.URL.Query().Get("frame-id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	post, err := db.CreateThread(tx, "", frameId, s.UserId, db.DRAFT)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	db.CommitTransaction(tx)

	t, err := template.ParseFiles("templates/q_and_a_form.html")

	if err != nil {
		errs = append(errs, err)
	}

	t.Execute(w, post)
}

func FindOrCreateCourseThread(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredErrorTemplate(&errs, "500", w, s)
	defer utils.LogErrors("FindOrCreateCourseThread", &errs)

	frameId, err := strconv.Atoi(r.URL.Query().Get("frame-id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	var post db.Post 

	post, err = db.GetOriginalPostForFrameAndUserQuery(tx, frameId, s.UserId)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	if post.Id == 0 {
		post, err = db.CreateThread(tx, "", frameId, s.UserId, db.DRAFT)
	}

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	db.CommitTransaction(tx)

	t, err := template.ParseFiles("templates/q_and_a_form.html")

	if err != nil {
		errs = append(errs, err)
	}

	t.Execute(w, post)

}

func FindOrCreateGeneralThread(w http.ResponseWriter, r *http.Request, s Session, errs *[]error) {
	defer DeferredErrorTemplate(errs, "500", w, s)

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	var post db.Post 

	post, err := db.GetMostRecentDraftGeneralPostForUserQuery(tx, s.UserId)

	if err != nil {
		*errs = append(*errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	if post.Id == 0 {
		post, err = db.CreateThread(tx, "", 0, s.UserId, db.DRAFT)
	}

	if err != nil {
		*errs = append(*errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	db.CommitTransaction(tx)

	t, err := template.ParseFiles("templates/forum/thread-form.html")

	if err != nil {
		*errs = append(*errs, err)
	}

	t.Execute(w, post)

}

func UpdatePost(w http. ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to save post text", &errs)
	defer utils.LogErrors("UpdatePost", &errs)

	r.ParseForm()

	postId, err := strconv.Atoi(r.URL.Query().Get("id"))
	status := r.URL.Query().Get("status")
	text := r.Form.Get("text")
	title := r.Form.Get("title")

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	_, err = db.UpdatePost(tx, postId, title, text, status)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	db.CommitTransaction(tx)
}

func PublishPost(w http. ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to publish post", &errs)
	defer utils.LogErrors("PublishPost", &errs)

	r.ParseForm()

	postId, err := strconv.Atoi(r.URL.Query().Get("id"))
	threadId := r.URL.Query().Get("thread_id")
	text := r.Form.Get("text")
	title := r.Form.Get("title")

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	_, err = db.UpdatePost(tx, postId, title, text, db.PUBLISHED)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	db.CommitTransaction(tx)

	redirect, err := strconv.ParseBool(r.URL.Query().Get("redirect"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	if redirect {
		w.Header().Set("HX-Redirect", "/forum/thread?thread_id=" + 
			threadId + "&reload=" +  
			strconv.FormatInt(time.Now().Unix(), 10) + "#bottom",
		) 
		w.WriteHeader(http.StatusPermanentRedirect)
	} else {
		ConstructToastMessage(w, "Success!")
	}
}

func MinimizeDraftPost(w http.ResponseWriter,r *http.Request,s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to minimize draft post", &errs)
	defer utils.LogErrors("MinimizeDraftPost", &errs)

	postId := r.URL.Query().Get("id")

	if len(postId) < 1 {
		errs = append(errs, errors.New("post id required but not present"))
		return
	}

	t, err := template.ParseFiles("templates/forum/post-form-mini.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	t.Execute(w, postId)
}

func CreatePost(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to reply", &errs)
	defer utils.LogErrors("CreatePost", &errs)

	r.ParseForm()

	threadId, err := strconv.Atoi(r.URL.Query().Get("thread-id"))
	text := r.Form.Get("text") 
	userId := s.UserId

	if err != nil {
		errs = append(errs, err)
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	p, err := db.CreatePost(tx, text, threadId, userId)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	db.CommitTransaction(tx)

	t, err := template.ParseFiles("templates/forum/post-form.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	t.Execute(w, p)
}

func GetPost(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to retrieve post", &errs)
	defer utils.LogErrors("GetPost", &errs)

	postId, err := strconv.Atoi(r.URL.Query().Get("id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	post, err := db.GetPostByIdQuery(tx, postId)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	db.CommitTransaction(tx)

	t, err := template.ParseFiles("templates/forum/post-form.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	t.Execute(w, post)
}

func HandleLogout(w http.ResponseWriter, r *http.Request) {
	defer GenericRecovery(w, Session{})

	err := sessionManager.Clear(r.Context())

	if err != nil {
		log.Printf("Error clearing session %v\n", err)
		ExecuteErrorTemplate("500", w, Session{})
		return
	}

	LoginPage(w, r)
}

func HandleRegister(w http.ResponseWriter, r *http.Request) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Error registering user", &errs)
	defer utils.LogErrors("Handle Register", &errs)
	defer GenericRecovery(w, Session{})

	r.ParseForm();

	email := r.Form.Get("email")
	firstName := r.Form.Get("first-name")
	lastName := r.Form.Get("last-name")
	password := r.Form.Get("password")
	confirmPassword := r.Form.Get("confirm-password")

	if confirmPassword != password {
		ConstructToastMessage(w, "Password fields must match")
		return
	}

	u := db.User{
		Email: email,
		FirstName: firstName,
		LastName: lastName,
		Password: password,
	}

	tx, cnx := db.BeginTransaction();
	defer cnx.Close()

	userId, err := db.CreateUser(tx, u, db.BasicRole, "")

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	u.Id = userId

	db.CommitTransaction(tx)

	sessionManager.Put(r.Context(), "LoggedIn", true)
	sessionManager.Put(r.Context(), "Role", u.Role)
	sessionManager.Put(r.Context(), "UserId", u.Id)

	http.Redirect(w, r, r.Header.Get("Host")+"/"+"courses?purchased=1", http.StatusSeeOther)
}

func HandleLogin(w http.ResponseWriter, r *http.Request) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Error logging in.", &errs)
	defer utils.LogErrors("HandleLogin", &errs)
	defer GenericRecovery(w, Session{})

	r.ParseForm()

	email := r.Form.Get("email")
	password := r.Form.Get("password")

	if len(email) == 0 {
		ConstructToastMessage(w, "Email is empty.")
		return
	}

	if len(password) == 0 {
		ConstructToastMessage(w, "Password is empty.")
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	user, err := db.GetUserByEmailQuery(tx, email)
	
	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	db.CommitTransaction(tx)

	if user.Id == 0 {
		ConstructToastMessage(w, "You are not a member, subscribe to TU today!")
		return
	}

	if !user.Active {
		ConstructToastMessage(w, "Please reset your password or log in with Google SSO if this is your first time.")
		return
	}

	err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password))

	if err != nil {
		errs = append(errs, err)
		return
	}

	sessionManager.Put(r.Context(), "LoggedIn", true)
	sessionManager.Put(r.Context(), "Role", user.Role)
	sessionManager.Put(r.Context(), "UserId", user.Id)

	referrer := r.Header.Get("Referer")

	namespace := strings.Split(referrer, "/")[3]

	if namespace == "auth" {
		http.Redirect(w, r, r.Header.Get("Host")+"/"+"courses?purchased=1", http.StatusSeeOther)
	} else {
		http.Redirect(w, r, r.Header.Get("Referer"), http.StatusSeeOther)
	}
}

func LectureBuilderPage(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredErrorTemplate(&errs, "500", w, s)
	defer utils.LogErrors("LectureBuilderPage", &errs)

	lectureId, err := strconv.Atoi(r.URL.Query().Get("lecture_id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	options, err := db.GetLectureOptions(tx, lectureId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	t := ConstructTemplate("templates/lecture-builder/lecture-builder.html")

	_, err = t.ParseFiles(
		"templates/lecture-builder/lecture-builder-form.html",
		"templates/lecture-builder/lecture-form.html",
		"templates/lecture-builder/frame-cards.html",
	)

	if err != nil {
		errs = append(errs, err)
		return
	}

	ExecuteTemplate(t, w, options, s)
}

// SearchLectures renders the clickable result list for the Lecture Builder
// search bar. It matches lecture titles and includes archived lectures; an empty
// query returns every lecture.
func SearchLectures(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to search lectures.", &errs)
	defer utils.LogErrors("SearchLectures", &errs)

	query := strings.TrimSpace(r.URL.Query().Get("q"))

	// Don't render the results box until the user has typed something.
	if query == "" {
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	lectures, err := db.SearchLecturesQuery(tx, query)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	t, err := template.ParseFiles("templates/lecture-builder/lecture-search-results.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	t.Execute(w, lectures)
}

// SearchCourses renders the clickable result list for the Course Builder search
// bar. It matches course titles; an empty query returns no results box.
func SearchCourses(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to search courses.", &errs)
	defer utils.LogErrors("SearchCourses", &errs)

	query := strings.TrimSpace(r.URL.Query().Get("q"))

	// Don't render the results box until the user has typed something.
	if query == "" {
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	courses, err := db.SearchCoursesQuery(tx, query)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	t, err := template.ParseFiles("templates/course-builder/course-search-results.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	t.Execute(w, courses)
}

func NullPartial(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer utils.LogErrors("NullPartial", &errs)

	t, err := template.ParseFiles("templates/null.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	t.Execute(w, nil)
}

func CreateLecture(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to create lecture.", &errs)
	defer utils.LogErrors("CreateLecture", &errs)

	r.ParseForm()

	lecture := db.Lecture{
		Title:       r.Form.Get("lecture-title"),
		Description: r.Form.Get("lecture-description"),
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	lecture, err := db.InsertLectureQuery(tx, lecture)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	http.Redirect(w, r, r.Header.Get("Host")+"/professor/lecture-builder?&lecture_id="+strconv.Itoa(lecture.Id), http.StatusSeeOther)
}

// ImportYoutubePlaylist creates one lecture per video in a YouTube playlist,
// using each video's title and description. The playlist is identified by a URL
// (or bare id) posted from the Lecture Builder.
func ImportYoutubePlaylist(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to import playlist.", &errs)
	defer utils.LogErrors("ImportYoutubePlaylist", &errs)

	r.ParseForm()

	apiKey := os.Getenv("YOUTUBE_API_KEY")

	if apiKey == "" {
		errs = append(errs, errors.New("YOUTUBE_API_KEY is not configured"))
		return
	}

	playlistId, err := youtube.ParsePlaylistID(r.Form.Get("playlist-url"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	videos, err := youtube.FetchPlaylistVideos(r.Context(), apiKey, playlistId)

	if err != nil {
		errs = append(errs, err)
		return
	}

	if len(videos) == 0 {
		errs = append(errs, errors.New("the playlist contained no videos"))
		return
	}

	lectures := make([]db.Lecture, 0, len(videos))

	for _, v := range videos {
		lectures = append(lectures, db.Lecture{
			Title:       v.Title,
			Description: v.Description,
			// Import the video itself as a media frame; the embed URL is what the
			// player iframe interpolates as its src.
			Frames: []db.Frame{
				{
					Title:      v.Title,
					Type:       db.Media,
					MediaFrame: db.MediaFrame{VideoSrc: v.EmbedURL},
				},
			},
		})
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	count, err := db.ImportLectures(tx, lectures)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	msg := fmt.Sprintf("Imported %d lecture(s).", count)

	if skipped := len(videos) - count; skipped > 0 {
		msg += fmt.Sprintf(" Skipped %d already imported.", skipped)
	}

	ConstructToastMessage(w, msg)
}

func UpdateLecture(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to update lecture.", &errs)
	defer utils.LogErrors("UpdateLecture", &errs)

	lectureId, err := strconv.Atoi(r.URL.Query().Get("lecture_id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	r.ParseForm()

	lecture := db.Lecture{
		Id:          lectureId,
		Title:       r.Form.Get("lecture-title"),
		Description: r.Form.Get("lecture-description"),
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	_, err = db.UpdateLectureQuery(tx, lecture)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	ConstructToastMessage(w, "Success!")
}

func CreateCourse(w http.ResponseWriter, r *http.Request, s Session, errs *[]error) {
	defer DeferredToastMessage(w, "Failed to create course.", errs)

	r.ParseForm()

	ownerId, err := strconv.Atoi(r.Form.Get("course-owner"))

	if err != nil {
		*errs = append(*errs, err)
		return
	} 


	cost, err := strconv.Atoi(r.Form.Get("course-cost"))

	if err != nil {
		*errs = append(*errs, err)
		return
	} 

	c := db.Course{
		Title:        r.Form.Get("course-title"),
		Description:  r.Form.Get("course-description"),
		Author:       r.Form.Get("course-author"),
		ThumbnailSrc: r.Form.Get("course-thumbnailsrc"),
		Cost: cost,
		OwnerId:      ownerId,
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	courseId, err := db.CreateCourse(tx, c)

	if err != nil {
		db.RollbackTransaction(err, tx)
		*errs = append(*errs, err)
		return
	}

	db.CommitTransaction(tx)

	http.Redirect(w, r, r.Header.Get("Host")+"/professor/course-builder?&course_id="+strconv.Itoa(int(courseId)), http.StatusSeeOther)
}

func PublishCourse(w http.ResponseWriter, r *http.Request, s Session, errs *[]error) {
	courseId, err := strconv.Atoi(r.URL.Query().Get("course_id"))

	if err != nil {
		*errs = append(*errs, err) 
		return
	} 

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	err = db.PublishCourseQuery(tx, courseId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		*errs = append(*errs, err)
		return
	}

	db.CommitTransaction(tx)

	ConstructToastMessage(w, "Published!")
}

func UpdateCourse(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to update course.", &errs)
	defer utils.LogErrors("UpdateCourse", &errs)

	qp := r.URL.Query()

	courseId, err := strconv.Atoi(qp.Get("course_id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	r.ParseForm()

	ownerId, err := strconv.Atoi(r.Form.Get("course-owner"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	cost, err := strconv.Atoi(r.Form.Get("course-cost"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	c := db.Course{
		Id:           courseId,
		Title:        r.Form.Get("course-title"),
		Description:  r.Form.Get("course-description"),
		Author:       r.Form.Get("course-author"),
		ThumbnailSrc: r.Form.Get("course-thumbnailsrc"),
		Cost: cost,
		OwnerId:      ownerId,
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	err = db.UpdateCourse(tx, c)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)
	ConstructToastMessage(w, "Success!")
}

func RemoveLecture(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to remove lecture.", &errs)
	defer utils.LogErrors("RemoveLecture", &errs)

	lectureId, err := strconv.Atoi(r.URL.Query().Get("lecture_id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	err = db.DeleteLectureQuery(tx, lectureId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	// Reload the builder with no lecture selected.
	w.Header().Set("HX-Redirect", "/professor/lecture-builder?lecture_id=0")
}

func AddLectureToCourse(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to add lecture to course.", &errs)
	defer utils.LogErrors("AddLectureToCourse", &errs)

	qp := r.URL.Query()

	courseId, err := strconv.Atoi(qp.Get("course_id"))
	lectureId, err := strconv.Atoi(qp.Get("lecture_id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	if courseId == 0 || lectureId == 0 {
		errs = append(errs, errors.New("course_id and lecture_id are required but not present"))
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	err = db.InsertCourseLectureQuery(tx, courseId, lectureId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	// Give already-enrolled users progress rows for the newly attached lecture.
	err = db.InsertUsersFramesForCourseLectureQuery(tx, courseId, lectureId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	options, err := db.GetCourseOptions(tx, s.UserId, s.Role, courseId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	t, err := template.ParseFiles(
		"templates/course-builder/lectures-panel.html",
	)

	if err != nil {
		errs = append(errs, err)
		return
	}

	t.Execute(w, options)
}

func ConstructToastMessage(w http.ResponseWriter, m string) {
	w.Header().Set("HX-Retarget", "#toast-message-container")
	w.Header().Set("HX-Reswap", "innerHTML")

	t, err := template.ParseFiles("templates/toast_message.html")

	if err != nil {
		log.Printf("Unable to parse html file %v\n", err)
	}

	t.Execute(w, m)
}

func RemoveLectureFromCourse(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to remove lecture from course.", &errs)
	defer utils.LogErrors("RemoveLectureFromCourse", &errs)

	qp := r.URL.Query()

	courseId, err := strconv.Atoi(qp.Get("course_id"))
	lectureId, err := strconv.Atoi(qp.Get("lecture_id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	err = db.RemoveCourseLectureQuery(tx, courseId, lectureId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	options, err := db.GetCourseOptions(tx, s.UserId, s.Role, courseId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	t, err := template.ParseFiles("templates/course-builder/lectures-panel.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	t.Execute(w, options)
}

func MoveLectureInCourse(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to reorder lecture.", &errs)
	defer utils.LogErrors("MoveLectureInCourse", &errs)

	qp := r.URL.Query()

	courseId, err := strconv.Atoi(qp.Get("course_id"))
	lectureId, err := strconv.Atoi(qp.Get("lecture_id"))
	direction := qp.Get("direction")

	if err != nil {
		errs = append(errs, err)
		return
	}

	if courseId == 0 || lectureId == 0 {
		errs = append(errs, errors.New("course_id and lecture_id are required but not present"))
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	err = db.MoveCourseLectureQuery(tx, courseId, lectureId, direction)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	options, err := db.GetCourseOptions(tx, s.UserId, s.Role, courseId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	t, err := template.ParseFiles("templates/course-builder/lectures-panel.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	t.Execute(w, options)
}

// importedVideos flattens youtube videos into the db layer's ImportedVideo so
// the db package stays free of any youtube-package dependency.
func importedVideos(videos []youtube.Video) []db.ImportedVideo {
	out := make([]db.ImportedVideo, 0, len(videos))

	for _, v := range videos {
		out = append(out, db.ImportedVideo{
			VideoId:     v.VideoId,
			Title:       v.Title,
			Description: v.Description,
			EmbedURL:    v.EmbedURL,
		})
	}

	return out
}

// ImportPlaylistAsCourse creates a course from a YouTube playlist: the playlist's
// metadata seeds the course, and each video becomes a lecture with a media frame.
// The course<->playlist link is saved so it can be synced later.
func ImportPlaylistAsCourse(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to import playlist as course.", &errs)
	defer utils.LogErrors("ImportPlaylistAsCourse", &errs)

	r.ParseForm()

	apiKey := os.Getenv("YOUTUBE_API_KEY")

	if apiKey == "" {
		errs = append(errs, errors.New("YOUTUBE_API_KEY is not configured"))
		return
	}

	playlistId, err := youtube.ParsePlaylistID(r.Form.Get("playlist-url"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	// Forbid importing the same playlist twice — "Sync Now" updates the existing
	// course instead. Checked before the network calls so it fails fast.
	checkTx, checkCnx := db.BeginTransaction()
	alreadyImported, err := db.PlaylistAlreadyImportedQuery(checkTx, playlistId)
	db.CommitTransaction(checkTx)
	checkCnx.Close()

	if err != nil {
		errs = append(errs, err)
		return
	}

	if alreadyImported {
		ConstructToastMessage(w, "This playlist has already been imported. Use Sync Now to update it.")
		return
	}

	info, err := youtube.FetchPlaylistInfo(r.Context(), apiKey, playlistId)

	if err != nil {
		errs = append(errs, err)
		return
	}

	videos, err := youtube.FetchPlaylistVideos(r.Context(), apiKey, playlistId)

	if err != nil {
		errs = append(errs, err)
		return
	}

	if len(videos) == 0 {
		errs = append(errs, errors.New("the playlist contained no videos"))
		return
	}

	course := db.Course{
		Title:        info.Title,
		Description:  info.Description,
		Author:       info.ChannelTitle,
		ThumbnailSrc: info.ThumbnailURL,
		OwnerId:      s.UserId,
		Cost:         1,
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	courseId, err := db.ImportCourseFromPlaylist(tx, course, playlistId, importedVideos(videos))

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	http.Redirect(w, r, r.Header.Get("Host")+"/professor/course-builder?course_id="+strconv.FormatInt(courseId, 10), http.StatusSeeOther)
}

// SyncPlaylists reconciles every imported course playlist with its current state
// on YouTube: metadata is refreshed, new videos become lectures, and lectures for
// removed videos are archived. Playlist reads happen outside the DB transactions
// so no transaction is held open across network calls.
func SyncPlaylists(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer utils.LogErrors("SyncPlaylists", &errs)

	apiKey := os.Getenv("YOUTUBE_API_KEY")

	if apiKey == "" {
		ConstructToastMessage(w, "YouTube sync is not configured.")
		return
	}

	tx, cnx := db.BeginTransaction()
	playlists, err := db.GetCoursePlaylistsQuery(tx)

	if err != nil {
		db.RollbackTransaction(err, tx)
		cnx.Close()
		errs = append(errs, err)
		ConstructToastMessage(w, "Failed to sync playlists.")
		return
	}

	db.CommitTransaction(tx)
	cnx.Close()

	synced := 0
	failed := 0

	for _, pl := range playlists {
		videos, err := youtube.FetchPlaylistVideos(r.Context(), apiKey, pl.YoutubePlaylistId)

		if err != nil {
			errs = append(errs, err)
			failed++
			continue
		}

		stx, scnx := db.BeginTransaction()

		err = db.SyncCoursePlaylist(stx, pl.CourseId, importedVideos(videos))

		if err != nil {
			db.RollbackTransaction(err, stx)
			scnx.Close()
			errs = append(errs, err)
			failed++
			continue
		}

		db.CommitTransaction(stx)
		scnx.Close()
		synced++
	}

	msg := fmt.Sprintf("Synced %d playlist(s).", synced)

	if failed > 0 {
		msg = fmt.Sprintf("Synced %d playlist(s); %d failed.", synced, failed)
	}

	ConstructToastMessage(w, msg)
}

func GetFrames(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to retrieve frames.", &errs)
	defer utils.LogErrors("GetFrames", &errs)

	lectureId, err := strconv.Atoi(r.URL.Query().Get("lecture_id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	lecture, err := db.GetLectureQuery(tx, lectureId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	t, err := template.ParseFiles("templates/lecture-builder/frame-cards.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	t.Execute(w, lecture)
}

func FrameForm(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to load frame form.", &errs)
	defer utils.LogErrors("FrameForm", &errs)

	lectureId, err := strconv.Atoi(r.URL.Query().Get("lecture_id"))
	frameId, err := strconv.Atoi(r.URL.Query().Get("frame_id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	fo, err := db.GetFrameOptions(tx, frameId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	if frameId == 0 {
		fo.Frame.LectureId = lectureId
	}

	t, err := template.ParseFiles("templates/lecture-builder/frame-form.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	t.Execute(w, fo)
}

func DeferredToastMessage(w http.ResponseWriter, msg string, errs *[]error) {
	if len(*errs) < 1 {
		return
	}

	ConstructToastMessage(w, msg)
}

func FrameTypeForm(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to load frame type questions", &errs)
	defer utils.LogErrors("FrameTypeForm", &errs)

	frameId, err := strconv.Atoi(r.URL.Query().Get("frame_id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	f, err := db.GetFrameByIdQuery(tx, frameId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	if f.Id == 0 {
		f.Type = r.URL.Query().Get("frame-type")
	}

	srcMap := frameTypeFormMap()
	t, err := template.ParseFiles(srcMap[f.Type])

	if err != nil {
		errs = append(errs, err)
		return
	}

	t.Execute(w, f)
}

func CreateFrame(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to create frame.", &errs)
	defer utils.LogErrors("CreateFrame", &errs)

	r.ParseForm()

	lectureId, err := strconv.Atoi(r.URL.Query().Get("lecture_id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	if lectureId == 0 {
		errs = append(errs, errors.New("Lecture id is required but not present"))
		return
	}

	frameType := r.Form.Get("frame-type")
	title := r.Form.Get("frame-title")

	if len(title) == 0 {
		errs = append(errs, errors.New("Title is required but not present"))
		return
	}

	if len(frameType) == 0 {
		errs = append(errs, errors.New("Frame type is required but not present"))
		return
	}

	f := db.Frame{
		Title:     title,
		Type:      frameType,
		LectureId: lectureId,
	}

	switch frameType {
	case db.QuestionsAndAnswers:
		f.QuestionsAndAnswersFrame = db.QuestionsAndAnswersFrame{}
	case db.Media:
		videoSrc := r.Form.Get("media-frame-video-src")

		if len(videoSrc) == 0 {
			errs = append(errs, errors.New("Video source is required but not present."))
			return
		}

		f.MediaFrame = db.MediaFrame{
			VideoSrc: videoSrc,
		}
	default:
		errs = append(errs, errors.New("Unknown frame type."))
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	_, err = db.CreateFrame(tx, f)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	ConstructToastMessage(w, "Success!")
	return
}

func UpdateFrame(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer utils.LogErrors("UpdateFrame", &errs)
	defer DeferredToastMessage(w, "Failed to update frame.", &errs)

	r.ParseForm()

	frameId, err := strconv.Atoi(r.URL.Query().Get("frame_id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	updateFrame := db.Frame{}
	updateFrame.Title = r.Form.Get("frame-title")
	updateFrame.Type = r.Form.Get("frame-type")

	switch updateFrame.Type {
	case db.QuestionsAndAnswers:
		// No-op for now
	case db.Media:
		mf := db.MediaFrame{}
		mf.VideoSrc = r.Form.Get("media-frame-video-src")
		updateFrame.MediaFrame = mf
	default:
		errs = append(errs, errors.New(fmt.Sprintf("Unknown frame type %v\n", updateFrame.Type)))
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	err = db.UpdateFrame(tx, frameId, updateFrame)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	ConstructToastMessage(w, "Success!")
	return
}

func DeleteFrame(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to delete frame", &errs)
	defer utils.LogErrors("DeleteFrame", &errs)

	frameId, err := strconv.Atoi(r.URL.Query().Get("frame_id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()
	err = db.DeleteFrame(tx, frameId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	t, err := template.ParseFiles("templates/null.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	t.Execute(w, nil)
}

func DecodeJwtPart(jwtPart string) (map[string]string, error) {
	var decoded map[string]string

	bytes, err := base64.RawURLEncoding.DecodeString(jwtPart)

	if err != nil {
		return decoded, err
	}

	json.Unmarshal(bytes, &decoded)

	return decoded, nil
}

func RegisterPage(w http.ResponseWriter, r *http.Request) {
	errs := make([]error, 0)
	defer utils.LogErrors("RegisterPage", &errs)
	defer DeferredErrorTemplate(&errs, "500", w, Session{})
	defer GenericRecovery(w, Session{})

	t := ConstructTemplate("templates/auth/register.html")
	ExecuteTemplate(t, w, nil, Session{})
}

func HandleGoogleLogin(w http.ResponseWriter, r *http.Request) {	
	errs := make([]error, 0)
	defer DeferredErrorTemplate(&errs, "500", w, Session{})
	defer utils.LogErrors("HandleGoogleLogin", &errs)
	defer GenericRecovery(w, Session{})

	r.ParseForm()

	jwtTokenString := r.Form.Get("credential")

	payload, err := idtoken.Validate(context.Background(), jwtTokenString, GOOGLE_AUD)

	if err != nil {
		errs = append(errs, err)
		return
	}

	claims := payload.Claims

	email, ok := claims["email"].(string)

	if !ok {
		errs = append(errs, errors.New("Unable to cast email to string"))
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	user, err := db.GetUserByEmailQuery(tx, email)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	if user.Id == 0 {
		err = errors.New("No user found.")
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	if !user.Active {
		err := db.ActivateUserQuery(tx, user.Id)

		if err != nil {
			errs = append(errs, err)
			db.RollbackTransaction(err, tx)
			return
		}
	}

	db.CommitTransaction(tx)

	sessionManager.Put(r.Context(), "LoggedIn", true)
	sessionManager.Put(r.Context(), "Role", user.Role)
	sessionManager.Put(r.Context(), "UserId", user.Id)

	referrer := r.Header.Get("Referer")

	namespace := strings.Split(referrer, "/")[3] 

	if namespace == "auth" {
		http.Redirect(w, r, r.Header.Get("Host")+"/"+"courses?purchased=1", http.StatusSeeOther)
	} else {
		http.Redirect(w, r, r.Header.Get("Referer"), http.StatusSeeOther)
	}
}


func AnnouncementsPage (w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer utils.LogErrors("AnnouncementsPage", &errs)
	defer DeferredErrorTemplate(&errs, "500", w, s)

	tx, cnx := db.BeginTransaction()
	defer cnx.Close();

	announcements, err := db.GetAnnouncementsOptions(tx)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	db.CommitTransaction(tx)

	t := ConstructTemplate("templates/announcements/announcements.html")
	_, err = t.ParseFiles("templates/announcements/announcement-list.html")
	_, err = t.ParseFiles("templates/announcements/form.html")

	ExecuteTemplate(t, w, announcements, s)
}

func UpdateAnnouncementForm (w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0) 
	defer utils.LogErrors("UpdateAnnouncementForm", &errs)
	defer DeferredToastMessage(w, "Failed to get announcement update form", &errs)
	
	announcementId, err := strconv.Atoi(r.URL.Query().Get("announcement-id"))

	if err != nil {
		errs = append(errs, err)
		return
	}	

	tx, cnx := db.BeginTransaction()
	defer cnx.Close();

	announcement, err := db.GetAnnouncementQuery(tx, announcementId)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	db.CommitTransaction(tx)

	t, err := template.ParseFiles("templates/announcements/form.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	err = t.Execute(w, announcement)

	if err != nil {
		errs = append(errs, err)
		return
	}
}

func CreateAnnouncement (w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer utils.LogErrors("AnnouncementsPage", &errs)
	defer DeferredToastMessage(w, "Failed to create announcement", &errs)

	r.ParseForm()

	title := r.Form.Get("title")
	announcementText := r.Form.Get("announcement-text")
	neverExpires := r.Form.Get("never-expires") == "on"
	var startsAt time.Time
	var endsAt time.Time
	tmpStartsAt := r.Form.Get("starts-at")

	if len(tmpStartsAt) < 1 {
		ConstructToastMessage(w, "Starts at is required for announcements.")
		return
	}

	startsAt, err := time.Parse(DATETIME_LAYOUT, tmpStartsAt)

	if err != nil {
		errs = append(errs, err)
		return
	}

	if !neverExpires {
		var err error 
		tmpEndsAt := r.Form.Get("ends-at")

		if len(tmpEndsAt) < 1 {
			ConstructToastMessage(w, "Ends at is required for annnouncements that expire.")
			return
		}

		endsAt, err = time.Parse(DATETIME_LAYOUT, tmpEndsAt)

		if err != nil {
			errs = append(errs, err)
			return
		}

		if startsAt.After(endsAt) {
			ConstructToastMessage(w, "Starts at must be before ends at.")
			return
		}
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close();

	err = db.CreateAnnouncement(tx, title, announcementText, startsAt, endsAt, neverExpires)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	announcements, err := db.GetAnnouncementsQuery(tx);

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	db.CommitTransaction(tx)
	
	t, err := template.ParseFiles("templates/announcements/announcement-list.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	err = t.Execute(w, announcements)

	if err != nil {
		errs = append(errs, err)
		return
	}
}

func UpdateAnnouncement (w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer utils.LogErrors("AnnouncementsPage", &errs)
	defer DeferredToastMessage(w, "Failed to update announcement", &errs)

	r.ParseForm()

	announcementId, err := strconv.Atoi(r.URL.Query().Get("announcement-id"))

	if err != nil {
		errs = append(errs, err)
		return 
	}

	title := r.Form.Get("title")
	announcementText := r.Form.Get("announcement-text")
	neverExpires := r.Form.Get("never-expires") == "on"
	var startsAt time.Time
	var endsAt time.Time

	tmpStartsAt := r.Form.Get("starts-at")

	if len(tmpStartsAt) < 1 {
		ConstructToastMessage(w, "Starts at is required.")
		return
	}

	startsAt, err = time.Parse(DATETIME_LAYOUT, tmpStartsAt)

	if err != nil {
		errs = append(errs, err)
		return
	}

	if !neverExpires {
		var err error
		tmpEndsAt := r.Form.Get("ends-at")

		if len(tmpEndsAt) < 1 {
			ConstructToastMessage(w, "Ends at is required for annnouncements that expire.")
			return
		}

		endsAt, err = time.Parse(DATETIME_LAYOUT, tmpEndsAt)

		if err != nil {
			errs = append(errs, err)
			return
		}

		if startsAt.After(endsAt) {
			ConstructToastMessage(w, "Starts at must be before ends at.")
			return
		}
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close();

	err = db.UpdateAnnouncementQuery(tx, announcementId, title, announcementText, startsAt, endsAt, neverExpires)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	announcements, err := db.GetAnnouncementsQuery(tx);

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	db.CommitTransaction(tx)
	
	t, err := template.ParseFiles("templates/announcements/announcement-list.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	err = t.Execute(w, announcements)

	if err != nil {
		errs = append(errs, err)
		return
	}
}

func GetNextAnnouncement(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer utils.LogErrors("GetNextAnnouncement", &errs) 

	announcementId, err := strconv.Atoi(r.URL.Query().Get("announcement-id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	ann, err := db.RotateToNextAnnouncement(tx, s.UserId, announcementId)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	db.CommitTransaction(tx)

	t, err := template.ParseFiles("templates/announcements/announcement.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	t.Execute(w, ann)
}

func DeleteAnnouncement(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer utils.LogErrors("DeleteAnnouncement", &errs) 
	defer DeferredToastMessage(w, "Failed to delete announcement", &errs)

	announcementId, err := strconv.Atoi(r.URL.Query().Get("announcement-id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	err = db.DeleteAnnouncementQuery(tx, announcementId)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	announcements, err := db.GetAnnouncementsQuery(tx);

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	db.CommitTransaction(tx)
	
	t, err := template.ParseFiles("templates/announcements/announcement-list.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	err = t.Execute(w, announcements)

	if err != nil {
		errs = append(errs, err)
		return
	}
}

func PasswordResetRequestForm(w http.ResponseWriter, r *http.Request) {
	errs := make([]error, 0)
	defer utils.LogErrors("GetNextAnnouncement", &errs) 
	defer DeferredToastMessage(w, "Failed to retrieve password reset form.", &errs)

	t, err := template.ParseFiles("templates/auth/password-reset-request-form.html")

	if err != nil {
		errs = append(errs, err)
	}

	err = t.Execute(w, nil)

	if err != nil {
		errs = append(errs, err)
	}
}

func PasswordResetForm(w http.ResponseWriter, r *http.Request) {
	errs := make([]error, 0)
	defer utils.LogErrors("PasswordResetForm", &errs)
	defer DeferredErrorTemplate(&errs, "500", w, Session{})

	urlToken := r.URL.Query().Get("token")

	if len(urlToken) < 1 {
		err := errors.New("URL Token is missing")
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	token, err := db.GetPasswordResetTokenQuery(tx, urlToken)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	db.CommitTransaction(tx)

	t := ConstructTemplate("templates/auth/password-reset-form.html")

	ExecuteTemplate(t, w, token, Session{})
}

func SendPasswordResetEmail(w http.ResponseWriter, r *http.Request) {
	errs := make([]error, 0)
	defer utils.LogErrors("GetNextAnnouncement", &errs) 
	defer DeferredToastMessage(w, "If an account exists, you will receive a reset email.", &errs)

	m := gomail.NewMessage()

	r.ParseForm()
	email := r.Form.Get("email")

	if len(email) < 1 {
		ConstructToastMessage(w, "Email is required to reset password.")
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	uuid, err := db.CreatePasswordResetToken(tx, email)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	db.CommitTransaction(tx)

	t, err := template.ParseFiles("templates/email/password-reset-email.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	var buf bytes.Buffer

	host := os.Getenv("HOST")

	if len(host) < 1 {
		errs = append(errs, errors.New("Host ENV variable not set"))
		return
	}

	resetPasswordUrl := host + "/auth/reset-password-form?token=" + uuid

	err = t.Execute(&buf, resetPasswordUrl)

	if err != nil {
		errs = append(errs, err)
		return
	}

	m.SetHeader("From", os.Getenv("SYSTEM_EMAIL_ADDRESS"))
	m.SetHeader("To", email)
	m.SetHeader("Subject", "Theory Underground: Password Reset")
	m.SetBody("text/html", buf.String())

	smtpPort, err := strconv.Atoi(os.Getenv("SMTP_PORT"))

	if err != nil {
		errs = append(errs, err)
	}

	d := gomail.NewDialer(os.Getenv("SMTP_HOST"), smtpPort, os.Getenv("SMTP_USERNAME"), os.Getenv("SMTP_PASSWORD"))

	if err := d.DialAndSend(m); err != nil {
		errs = append(errs, err)
		return
	}

	ConstructToastMessage(w, "If an account exists, you will receive a reset email.")
}

func ResetPassword(w http.ResponseWriter, r *http.Request) {
	errs := make([]error, 0)
	defer utils.LogErrors("ResetPassword", &errs)
	defer DeferredToastMessage(w, "Failed to reset password. Reset links are only valid for a limited time after request.", &errs)

	r.ParseForm()
	token := r.URL.Query().Get("token")
	email := r.URL.Query().Get("email")
	password := r.Form.Get("password")
	confirmPassword := r.Form.Get("confirm-password")

	if password != confirmPassword {
		ConstructToastMessage(w, "Password fields must match.")
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	user, err := db.GetUserByEmailQuery(tx, email)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	if user.Id == 0 {
		err := errors.New("No user found")
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	if !user.Active {
		err := db.ActivateUserQuery(tx, user.Id)
		if err != nil {
			errs = append(errs, err)
			db.RollbackTransaction(err, tx)
			return
		}
	}

	err = db.UpdatePassword(tx, token, email, password)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	db.CommitTransaction(tx)

	w.Header().Set("HX-Redirect", os.Getenv("HOST") + "/auth/login")
}

func CreateFakeToken(w http.ResponseWriter, r *http.Request) {
	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	uuid, err := db.CreatePasswordResetToken(tx, "nineteenthbrumaire@gmail.com")

	if err != nil {
		db.RollbackTransaction(err, tx)
		return
	}

	log.Printf("UUID: %d\n", uuid)

	db.CommitTransaction(tx)
}

func HelpPage(w http.ResponseWriter, r *http.Request) {
	errs := make([]error, 0)
	defer utils.LogErrors("HelpPage", &errs)
	defer DeferredErrorTemplate(&errs, "500", w, Session{})

	t := ConstructTemplate("templates/public/help.html")

	referrer := r.Header.Get("Referer")
	returnUrl := "/"

	if len(referrer) > 1 {
		returnUrl = referrer
	} 

	ExecuteTemplate(t, w, returnUrl, Session{})
}

func ThreadFormPage(w http.ResponseWriter, r *http.Request, s Session) {
	t := ConstructTemplate("templates/forum/thread-form-page.html")

	referrerUrl := r.Header.Get("Referer")
	referrerUrl = forumReturnUrl(referrerUrl)

	ExecuteTemplate(t, w, referrerUrl, s);
}

func MobileMenuFragment(w http.ResponseWriter, r *http.Request, s Session, errs *[] error) {
	t, err := template.ParseFiles("templates/navigation/mobile-menu.html")
	defer DeferredToastMessage(w, "Failed to fetch mobile menu", errs)

	if err != nil {
		*errs = append(*errs, err)
		return
	}

	err =  t.Execute(w, s)

	if err != nil {
		*errs = append(*errs, err)
		return
	}
}

func NavbarFragment(w http.ResponseWriter, r *http.Request, s Session, errs *[] error) {
	defer DeferredToastMessage(w, "Failed to fetch navbar", errs)

	t, err := template.ParseFiles("templates/navbar.html")

	if err != nil {
		*errs = append(*errs, err)
		return
	}

	err =  t.Execute(w, s)

	if err != nil {
		*errs = append(*errs, err)
		return
	}
}

// FeaturedLecturersPage renders the public list of featured lecturers, ordered
// as configured by an administrator.
func FeaturedLecturersPage(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer utils.LogErrors("FeaturedLecturersPage", &errs)
	defer DeferredErrorTemplate(&errs, "500", w, s)

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	lecturers, err := db.GetFeaturedLecturersQuery(tx)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	t := ConstructTemplate("templates/featured-lecturers/featured-lecturers.html")

	ExecuteTemplate(t, w, lecturers, s)
}

// FeaturedLecturersPage renders the public list of featured lecturers, ordered
// as configured by an administrator.
func ResourcesPage(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer utils.LogErrors("ResourcesPage", &errs)
	defer DeferredErrorTemplate(&errs, "500", w, s)

	t := ConstructTemplate("templates/resources.html")

	ExecuteTemplate(t, w, nil, s)
}

// renderFeaturedLecturerList writes the admin list partial; shared by the create,
// update, delete and reorder handlers, all of which re-render the whole list.
func renderFeaturedLecturerList(w http.ResponseWriter, lecturers []db.FeaturedLecturer, errs *[]error) {
	t, err := template.ParseFiles("templates/featured-lecturers/list.html")

	if err != nil {
		*errs = append(*errs, err)
		return
	}

	if err := t.Execute(w, lecturers); err != nil {
		*errs = append(*errs, err)
	}
}

func AdminFeaturedLecturersPage(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer utils.LogErrors("AdminFeaturedLecturersPage", &errs)
	defer DeferredErrorTemplate(&errs, "500", w, s)

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	options, err := db.GetFeaturedLecturersOptions(tx)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	t := ConstructTemplate("templates/featured-lecturers/admin.html")
	_, err = t.ParseFiles(
		"templates/featured-lecturers/list.html",
		"templates/featured-lecturers/form.html",
	)

	if err != nil {
		errs = append(errs, err)
		return
	}

	ExecuteTemplate(t, w, options, s)
}

func UpdateFeaturedLecturerForm(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer utils.LogErrors("UpdateFeaturedLecturerForm", &errs)
	defer DeferredToastMessage(w, "Failed to get featured lecturer form", &errs)

	id, err := strconv.Atoi(r.URL.Query().Get("id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	lecturer, err := db.GetFeaturedLecturerQuery(tx, id)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	t, err := template.ParseFiles("templates/featured-lecturers/form.html")

	if err != nil {
		errs = append(errs, err)
		return
	}

	if err := t.Execute(w, lecturer); err != nil {
		errs = append(errs, err)
	}
}

func CreateFeaturedLecturer(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer utils.LogErrors("CreateFeaturedLecturer", &errs)
	defer DeferredToastMessage(w, "Failed to create featured lecturer", &errs)

	r.ParseForm()

	imageSrc := r.Form.Get("image-src")
	text := r.Form.Get("lecturer-text")

	if len(imageSrc) == 0 || len(text) == 0 {
		ConstructToastMessage(w, "Image and text are required.")
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	err := db.InsertFeaturedLecturerQuery(tx, imageSrc, text)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	lecturers, err := db.GetFeaturedLecturersQuery(tx)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	renderFeaturedLecturerList(w, lecturers, &errs)
}

func UpdateFeaturedLecturer(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer utils.LogErrors("UpdateFeaturedLecturer", &errs)
	defer DeferredToastMessage(w, "Failed to update featured lecturer", &errs)

	id, err := strconv.Atoi(r.URL.Query().Get("id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	r.ParseForm()

	imageSrc := r.Form.Get("image-src")
	text := r.Form.Get("lecturer-text")

	if len(imageSrc) == 0 || len(text) == 0 {
		ConstructToastMessage(w, "Image and text are required.")
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	err = db.UpdateFeaturedLecturerQuery(tx, id, imageSrc, text)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	lecturers, err := db.GetFeaturedLecturersQuery(tx)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	renderFeaturedLecturerList(w, lecturers, &errs)
}

func DeleteFeaturedLecturer(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer utils.LogErrors("DeleteFeaturedLecturer", &errs)
	defer DeferredToastMessage(w, "Failed to delete featured lecturer", &errs)

	id, err := strconv.Atoi(r.URL.Query().Get("id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	err = db.DeleteFeaturedLecturerQuery(tx, id)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	lecturers, err := db.GetFeaturedLecturersQuery(tx)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	renderFeaturedLecturerList(w, lecturers, &errs)
}

func MoveFeaturedLecturer(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer utils.LogErrors("MoveFeaturedLecturer", &errs)
	defer DeferredToastMessage(w, "Failed to reorder featured lecturer", &errs)

	id, err := strconv.Atoi(r.URL.Query().Get("id"))

	if err != nil {
		errs = append(errs, err)
		return
	}

	direction := r.URL.Query().Get("direction")

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	err = db.MoveFeaturedLecturerQuery(tx, id, direction)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	lecturers, err := db.GetFeaturedLecturersQuery(tx)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	renderFeaturedLecturerList(w, lecturers, &errs)
}

func DBStatsPage(w http.ResponseWriter, r *http.Request, s Session, errs *[] error) {
	defer DeferredErrorTemplate(errs, "500", w, s)

	stats := db.DB_POOL.Stats()

	t := ConstructTemplate("templates/admin/db-stats.html")
	
	ExecuteTemplate(t, w, stats, s)
}

func PurchaseCourse(w http.ResponseWriter, r *http.Request, s Session, errs *[] error) {
	defer DeferredToastMessage(w, "Failed to purchase course.", errs)

	courseId, err := strconv.Atoi(r.URL.Query().Get("course-id"))

	if err != nil {
		*errs = append(*errs, err)
		return
	}

	t, err := template.ParseFiles("templates/courses/course-card-content.html")

	if err != nil {
		*errs = append(*errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	err = db.PurchaseCourse(tx, courseId, s.UserId)

	var insufficientFundsErr db.InsufficientFundsError

	if errors.As(err, &insufficientFundsErr) {
		db.RollbackTransaction(err, tx)
		ConstructToastMessage(w, insufficientFundsErr.Error())
		return
	} else if err != nil {
		db.RollbackTransaction(err, tx)
		*errs = append(*errs, err)
		return
	}

	course, err := db.GetCourseQuery(tx, courseId, s.UserId) 

	if err != nil {
		db.RollbackTransaction(err, tx)
		*errs = append(*errs, err)
		return
	}

	db.CommitTransaction(tx)

	w.Header().Set("HX-Trigger", JS_EVENT_ACCOUNT_BALANCE_UPDATED)

	err =  t.Execute(w, course)

	if err != nil {
		*errs = append(*errs, err)
		return
	}
}

func PurchaseLecture(w http.ResponseWriter, r *http.Request, s Session, errs *[]error) {
	defer DeferredToastMessage(w, "Failed to purchase lecture.", errs)

	lectureId, err := strconv.Atoi(r.URL.Query().Get("lecture-id"))

	if err != nil {
		*errs = append(*errs, err)
		return
	}

	t, err := template.ParseFiles("templates/courses/lecture-row.html")

	if err != nil {
		*errs = append(*errs, err)
		return
	}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	err = db.PurchaseLecture(tx, lectureId, s.UserId)

	var insufficientFundsErr db.InsufficientFundsError

	if errors.As(err, &insufficientFundsErr) {
		db.RollbackTransaction(err, tx)
		ConstructToastMessage(w, insufficientFundsErr.Error())
		return
	} else if err != nil {
		db.RollbackTransaction(err, tx)
		*errs = append(*errs, err)
		return
	}

	lecture, err := db.GetUserLectureQuery(tx, lectureId, s.UserId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		*errs = append(*errs, err)
		return
	}

	db.CommitTransaction(tx)

	w.Header().Set("HX-Trigger", JS_EVENT_ACCOUNT_BALANCE_UPDATED)

	err = t.Execute(w, lecture)

	if err != nil {
		*errs = append(*errs, err)
		return
	}
}

func GetAccountBalance(w http.ResponseWriter, r *http.Request, s Session, errs *[] error) {
	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	accountBalance, err := db.GetAccountBalanceQuery(tx, s.UserId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		*errs = append(*errs, err)
		return
	}

	db.CommitTransaction(tx)

	fmt.Fprint(w, "", accountBalance)
}

func ProfilePage(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredErrorTemplate(&errs, "500", w, s)
	defer utils.LogErrors("ProfilePage", &errs)

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	options, err := db.GetProfileOptions(tx, s.UserId)

	if err != nil {
		db.RollbackTransaction(err, tx)
		errs = append(errs, err)
		return
	}

	db.CommitTransaction(tx)

	t := ConstructTemplate("templates/profile/profile.html")

	ExecuteTemplate(t, w, options, s)
}

// Subscribe starts a hosted Stripe Checkout for the chosen tier and redirects the
// user to it. The tier is resolved to its Stripe product server-side, then to an
// active price, so the client cannot choose an arbitrary product.
func Subscribe(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to start subscription.", &errs)
	defer utils.LogErrors("Subscribe", &errs)

	apiKey := os.Getenv("STRIPE_KEY")

	if apiKey == "" {
		ConstructToastMessage(w, "Payments are not configured.")
		return
	}

	tier := r.URL.Query().Get("tier")

	tx, cnx := db.BeginTransaction()
	level, err := db.GetSubscriptionLevelByNameQuery(tx, tier)
	user, userErr := db.GetUserByIdQuery(tx, s.UserId)
	db.CommitTransaction(tx)
	cnx.Close()

	if err != nil {
		errs = append(errs, err)
		return
	}

	if userErr != nil {
		errs = append(errs, userErr)
		return
	}

	if level.StripeId == "" {
		ConstructToastMessage(w, "That subscription tier is not available.")
		return
	}

	priceId, err := stripe.GetActivePriceForProduct(apiKey, level.StripeId)

	if err != nil {
		errs = append(errs, err)
		return
	}

	host := os.Getenv("HOST")

	checkoutURL, err := stripe.CreateSubscriptionCheckout(apiKey, priceId, user.Email, host+"/profile", host+"/profile")

	if err != nil {
		errs = append(errs, err)
		return
	}

	w.Header().Set("HX-Redirect", checkoutURL)
}

// Unsubscribe opens the hosted Stripe Billing Portal (where the user can cancel
// their subscription) for the Stripe customer matching their email.
func Unsubscribe(w http.ResponseWriter, r *http.Request, s Session) {
	errs := make([]error, 0)
	defer DeferredToastMessage(w, "Failed to open subscription management.", &errs)
	defer utils.LogErrors("Unsubscribe", &errs)

	apiKey := os.Getenv("STRIPE_KEY")

	if apiKey == "" {
		ConstructToastMessage(w, "Payments are not configured.")
		return
	}

	tx, cnx := db.BeginTransaction()
	user, err := db.GetUserByIdQuery(tx, s.UserId)
	db.CommitTransaction(tx)
	cnx.Close()

	if err != nil {
		errs = append(errs, err)
		return
	}

	customerId, found, err := stripe.GetCustomerIdByEmail(apiKey, user.Email)

	if err != nil {
		errs = append(errs, err)
		return
	}

	if !found {
		ConstructToastMessage(w, "No Stripe customer is associated with your account.")
		return
	}

	host := os.Getenv("HOST")

	portalURL, err := stripe.CreateBillingPortalSession(apiKey, customerId, host+"/profile")

	if err != nil {
		errs = append(errs, err)
		return
	}

	w.Header().Set("HX-Redirect", portalURL)
}

func RootRedirect(w http.ResponseWriter, r *http.Request, s Session, errs *[]error) {
	http.Redirect(w, r, r.Header.Get("Host") + "/" + "courses?purchased=1", http.StatusSeeOther)
}

func PurchaseConfirmModal(w http.ResponseWriter, r *http.Request, s Session, errs *[]error) {
	DeferredToastMessage(w, "Failed to get purchase confirm modal", errs)

	courseId, err := strconv.Atoi(r.URL.Query().Get("course-id"))

	if err != nil {
		*errs = append(*errs, err)
		return
	}

	t, err := template.ParseFiles("templates/courses/purchase-confirm-modal.html")

	if err != nil {
		*errs = append(*errs, err)
		return
	}

	err = t.Execute(w, courseId)

	if err != nil {
		*errs = append(*errs, err)
		return
	}
}

var sessionManager *scs.SessionManager

func main() {
	_, err := db.DB_POOL.Exec(`
		CREATE TABLE IF NOT EXISTS sessions (
			token TEXT PRIMARY KEY,
			data BLOB NOT NULL,
			expiry REAL NOT NULL
		);
		CREATE INDEX IF NOT EXISTS sessions_expiry_idx ON sessions(expiry);
	`)
	if err != nil {
		log.Fatalf("Failed to create sessions table: %v\n", err)
	}

	// Ensure the lecture-purchase schema exists on databases created before
	// individual lecture purchases were added (init.sql covers fresh databases).
	_, err = db.DB_POOL.Exec(`
		CREATE TABLE IF NOT EXISTS users_lectures (
			id INTEGER PRIMARY KEY,
			user_id INTEGER NOT NULL,
			lecture_id INTEGER NOT NULL,
			CONSTRAINT unique_lecture_and_user UNIQUE(user_id, lecture_id),
			FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE ON UPDATE NO ACTION,
			FOREIGN KEY (lecture_id) REFERENCES lectures (id) ON DELETE CASCADE ON UPDATE NO ACTION
		);
		CREATE INDEX IF NOT EXISTS idx_users_lectures_user_id ON users_lectures(user_id);
		INSERT INTO transaction_types (transaction_type_name)
			SELECT 'Lecture Purchase'
			WHERE NOT EXISTS (SELECT 1 FROM transaction_types WHERE transaction_type_name = 'Lecture Purchase');
	`)
	if err != nil {
		log.Fatalf("Failed to create users_lectures schema: %v\n", err)
	}

	// Featured lecturers schema (init.sql covers fresh databases).
	_, err = db.DB_POOL.Exec(`
		CREATE TABLE IF NOT EXISTS featured_lecturers (
			id INTEGER PRIMARY KEY,
			image_src TEXT NOT NULL,
			lecturer_text TEXT NOT NULL,
			lecturer_order INTEGER NOT NULL
		);
	`)
	if err != nil {
		log.Fatalf("Failed to create featured_lecturers schema: %v\n", err)
	}

	// Playlist-import schema: links courses to the YouTube playlist they were
	// imported from and lectures to their source video (init.sql covers fresh
	// databases).
	_, err = db.DB_POOL.Exec(`
		CREATE TABLE IF NOT EXISTS course_playlists (
			id INTEGER PRIMARY KEY,
			course_id INTEGER NOT NULL,
			youtube_playlist_id TEXT NOT NULL,
			CONSTRAINT unique_course_playlist UNIQUE(course_id),
			FOREIGN KEY (course_id) REFERENCES courses (id) ON DELETE CASCADE ON UPDATE NO ACTION
		);
		CREATE TABLE IF NOT EXISTS lecture_videos (
			id INTEGER PRIMARY KEY,
			lecture_id INTEGER NOT NULL,
			youtube_video_id TEXT NOT NULL,
			CONSTRAINT unique_lecture_video UNIQUE(lecture_id),
			FOREIGN KEY (lecture_id) REFERENCES lectures (id) ON DELETE CASCADE ON UPDATE NO ACTION
		);
	`)
	if err != nil {
		log.Fatalf("Failed to create playlist-import schema: %v\n", err)
	}

	sessionManager = scs.New()
	sessionManager.Store = sqlite3store.New(db.DB_POOL)
	sessionManager.Lifetime = 24 * time.Hour

	fs_js := http.FileServer(http.Dir("./assets/javascript"))
	fs_css := http.FileServer(http.Dir("./assets/css"))
	fs_video := http.FileServer(http.Dir("./assets/videos"))
	fs_images := http.FileServer(http.Dir("./assets/images"))

	sqlDB := db.OpenDatabase()

	mux := http.NewServeMux()

	mux.Handle("/javascript/", http.StripPrefix("/javascript/", fs_js))
	mux.Handle("/css/", http.StripPrefix("/css/", fs_css))
	mux.Handle("/videos/", http.StripPrefix("/videos/", fs_video))
	mux.Handle("/images/", http.StripPrefix("/images/", fs_images))

	// Auth Pages
	mux.HandleFunc("GET /auth/login", LoginPage)
	mux.HandleFunc("GET /auth/register", RegisterPage)
	mux.HandleFunc("GET /auth/reset-password-form", PasswordResetForm)

	// Auth Routes
	mux.HandleFunc("POST /auth/login/google", HandleGoogleLogin)
	mux.HandleFunc("POST /auth/login", HandleLogin)

	// Public Routes
	mux.HandleFunc("GET /help", HelpPage)
	
	// For MVP we will be only ingesting users who are subscribers into the 
	// app.
	//mux.HandleFunc("POST /auth/register", HandleRegister)
	mux.HandleFunc("POST /auth/logout", HandleLogout)
	mux.HandleFunc("GET /auth/password-reset-request-form", PasswordResetRequestForm)
	mux.HandleFunc("POST /auth/send-password-reset-email", SendPasswordResetEmail)
	mux.HandleFunc("POST /auth/reset-password", ResetPassword)

	// Page Routes - Basic User
	mux.HandleFunc("/", GenericMiddleware(sqlDB, RootRedirect))
	mux.HandleFunc("/courses", GenericMiddleware(sqlDB, pageHandler(CoursesPage)))
	mux.HandleFunc("/course", GenericMiddleware(sqlDB, pageHandler(CoursePage)))
	mux.HandleFunc("/frame", GenericMiddleware(sqlDB, pageHandler(FramePage)))
	mux.HandleFunc("/forum", GenericMiddleware(sqlDB, pageHandler(ForumPage)))
	mux.HandleFunc("GET /featured-lecturers", GenericMiddleware(sqlDB, pageHandler(FeaturedLecturersPage)))
	mux.HandleFunc("GET /profile", GenericMiddleware(sqlDB, pageHandler(ProfilePage)))
	mux.HandleFunc("POST /subscribe", GenericMiddleware(sqlDB, pageHandler(Subscribe)))
	mux.HandleFunc("POST /unsubscribe", GenericMiddleware(sqlDB, pageHandler(Unsubscribe)))
	mux.HandleFunc("GET /resources", GenericMiddleware(sqlDB, pageHandler(ResourcesPage)))

	// Action Routes - Basic User
	mux.HandleFunc("/generic-remove", GenericMiddleware(sqlDB, pageHandler(NullPartial)))
	mux.HandleFunc("GET /next-announcement", GenericMiddleware(sqlDB, pageHandler(GetNextAnnouncement)))
	mux.HandleFunc("POST /purchase-course", GenericMiddleware(sqlDB, PurchaseCourse))
	mux.HandleFunc("POST /purchase-lecture", GenericMiddleware(sqlDB, PurchaseLecture))
	mux.HandleFunc("GET /account-balance", GenericMiddleware(sqlDB, GetAccountBalance))
	mux.HandleFunc("GET /purchase-confirm-modal", GenericMiddleware(sqlDB, PurchaseConfirmModal))

	// Fragment Routes - Basic User
	mux.HandleFunc("/mobile-menu", GenericMiddleware(sqlDB, MobileMenuFragment))
	mux.HandleFunc("/navbar", GenericMiddleware(sqlDB, NavbarFragment))

	// Action Routes - Forum 
	/*
	mux.HandleFunc("/forum/thread", GenericMiddleware(sqlDB, pageHandler(ThreadPage)))
	mux.HandleFunc("/forum/minimize-draft-post", GenericMiddleware(sqlDB, pageHandler(MinimizeDraftPost)))
	mux.HandleFunc("POST /forum/thread", GenericMiddleware(sqlDB, pageHandler(CreateThread)))
	mux.HandleFunc("PUT /forum/find-or-create-course-thread", GenericMiddleware(sqlDB, pageHandler(FindOrCreateCourseThread)))
	mux.HandleFunc("PUT /forum/find-or-create-general-thread", GenericMiddleware(sqlDB, FindOrCreateGeneralThread))
	mux.HandleFunc("POST /forum/post", GenericMiddleware(sqlDB, pageHandler(CreatePost)))
	mux.HandleFunc("PUT /forum/post", GenericMiddleware(sqlDB, pageHandler(UpdatePost)))
	mux.HandleFunc("PUT /forum/publish-post", GenericMiddleware(sqlDB, pageHandler(PublishPost)))
	mux.HandleFunc("GET /forum/post", GenericMiddleware(sqlDB, pageHandler(GetPost)))
	mux.HandleFunc("GET /forum/thread-form-page", GenericMiddleware(sqlDB, pageHandler(ThreadFormPage)))
	*/

	// Page & Partial Routes - Professor
	mux.HandleFunc("/professor/course-builder", GenericMiddleware(sqlDB, pageHandler(CourseBuilderPage)))
	mux.HandleFunc("/professor/course-builder/search", GenericMiddleware(sqlDB, pageHandler(SearchCourses)))
	mux.HandleFunc("POST /professor/course-builder/import-playlist", GenericMiddleware(sqlDB, pageHandler(ImportPlaylistAsCourse)))
	mux.HandleFunc("POST /professor/course-builder/sync-playlists", GenericMiddleware(sqlDB, pageHandler(SyncPlaylists)))
	mux.HandleFunc("/professor/lecture-builder", GenericMiddleware(sqlDB, pageHandler(LectureBuilderPage)))
	mux.HandleFunc("/professor/lecture-builder/frames", GenericMiddleware(sqlDB, pageHandler(GetFrames)))
	mux.HandleFunc("/professor/lecture-builder/frame-form", GenericMiddleware(sqlDB, pageHandler(FrameForm)))
	mux.HandleFunc("/professor/lecture-builder/frame-type-form", GenericMiddleware(sqlDB, pageHandler(FrameTypeForm)))

	// Action Routes - Professor
	mux.HandleFunc("/professor/course-builder/create-course", GenericMiddleware(sqlDB, CreateCourse))
	mux.HandleFunc("/professor/course-builder/publish-course", GenericMiddleware(sqlDB, PublishCourse))
	mux.HandleFunc("/professor/course-builder/update-course", GenericMiddleware(sqlDB, pageHandler(UpdateCourse)))

	// Packaging lectures into a course
	mux.HandleFunc("/professor/course-builder/add-lecture", GenericMiddleware(sqlDB, pageHandler(AddLectureToCourse)))
	mux.HandleFunc("/professor/course-builder/remove-lecture", GenericMiddleware(sqlDB, pageHandler(RemoveLectureFromCourse)))
	mux.HandleFunc("/professor/course-builder/move-lecture", GenericMiddleware(sqlDB, pageHandler(MoveLectureInCourse)))

	// Authoring lectures
	mux.HandleFunc("/professor/lecture-builder/search", GenericMiddleware(sqlDB, pageHandler(SearchLectures)))
	mux.HandleFunc("/professor/lecture-builder/import-playlist", GenericMiddleware(sqlDB, pageHandler(ImportYoutubePlaylist)))
	mux.HandleFunc("/professor/lecture-builder/create-lecture", GenericMiddleware(sqlDB, pageHandler(CreateLecture)))
	mux.HandleFunc("/professor/lecture-builder/update-lecture", GenericMiddleware(sqlDB, pageHandler(UpdateLecture)))
	mux.HandleFunc("/professor/lecture-builder/remove-lecture", GenericMiddleware(sqlDB, pageHandler(RemoveLecture)))

	mux.HandleFunc("/professor/lecture-builder/create-frame", GenericMiddleware(sqlDB, pageHandler(CreateFrame)))
	mux.HandleFunc("/professor/lecture-builder/update-frame", GenericMiddleware(sqlDB, pageHandler(UpdateFrame)))
	mux.HandleFunc("/professor/lecture-builder/remove-frame", GenericMiddleware(sqlDB, pageHandler(DeleteFrame)))

	// Page Routes - Admin
	mux.HandleFunc("GET /administrator/announcements", GenericMiddleware(sqlDB, pageHandler(AnnouncementsPage)))
	mux.HandleFunc("GET /administrator/db-stats", GenericMiddleware(sqlDB, DBStatsPage))
	mux.HandleFunc("GET /administrator/featured-lecturers", GenericMiddleware(sqlDB, pageHandler(AdminFeaturedLecturersPage)))

	// Action Routes - Admin
	mux.HandleFunc("POST /administrator/announcements", GenericMiddleware(sqlDB, pageHandler(CreateAnnouncement)))
	mux.HandleFunc("PUT /administrator/announcements", GenericMiddleware(sqlDB, pageHandler(UpdateAnnouncement)))
	mux.HandleFunc("DELETE /administrator/announcements", GenericMiddleware(sqlDB, pageHandler(DeleteAnnouncement)))
	mux.HandleFunc("GET /administrator/announcements/update-form", GenericMiddleware(sqlDB, pageHandler(UpdateAnnouncementForm)))

	mux.HandleFunc("POST /administrator/featured-lecturers", GenericMiddleware(sqlDB, pageHandler(CreateFeaturedLecturer)))
	mux.HandleFunc("PUT /administrator/featured-lecturers", GenericMiddleware(sqlDB, pageHandler(UpdateFeaturedLecturer)))
	mux.HandleFunc("DELETE /administrator/featured-lecturers", GenericMiddleware(sqlDB, pageHandler(DeleteFeaturedLecturer)))
	mux.HandleFunc("GET /administrator/featured-lecturers/update-form", GenericMiddleware(sqlDB, pageHandler(UpdateFeaturedLecturerForm)))
	mux.HandleFunc("PUT /administrator/featured-lecturers/move", GenericMiddleware(sqlDB, pageHandler(MoveFeaturedLecturer)))

	utils.LoadEnvironmentVariables(ValidateEnvs, ".")

	file := InitLogging()
	defer closeLogging(file)

	err = http.ListenAndServe(":9090", sessionManager.LoadAndSave(mux))

	if err != nil {
		log.Fatal("Unable to start http server: ", err)
	}
}
