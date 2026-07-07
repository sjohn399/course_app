package db

import (
	"time"
	"log"
	"context"
	"fmt"
	"errors"
	"slices"
	"sync"
	"database/sql"
	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"os"
)

var (
	DB_POOL *sql.DB
	dbOnce  sync.Once
)

func OpenDatabase() *sql.DB {
	dbOnce.Do(func() {
		// Check for database path from environment variable, default to /data/tu.db for production
		dbPath := os.Getenv("DB_PATH")

		if dbPath == "" {
			dbPath = "/data/tu.db"
			// Fall back to local path if /data doesn't exist (for local development)
			if _, err := os.Stat("/data"); os.IsNotExist(err) {
				dbPath = "tu.db"
			}
		}

		_, err := os.Stat(dbPath)

		if errors.Is(err, os.ErrNotExist) {
			log.Fatalf("Database file is not present at %s", dbPath)
		}

		d, err := sql.Open("sqlite3", dbPath)

		if err != nil {
			log.Fatalf("Unable to obtain connection to database: %v\n", err)
		}

		_, err = d.Exec("PRAGMA journal_mode = wal; PRAGMA busy_timeout = 5000; PRAGMA synchronous = normal; PRAGMA foreign_keys = on")

		if err != nil {
			log.Fatalf("Failed to execute pragma commands: %v.\n", err)
		}

		DB_POOL = d
	})

	return DB_POOL
}

func init() {
	OpenDatabase()
}

// This is not the correct way to use a context, but I am
// leaving this here to be conspicious about what I did.
var BG_CONTEXT = context.Background()
var SQL_TX_OPTIONS = sql.TxOptions{}

func GetDBConnection() *sql.Conn {
	conn, err := DB_POOL.Conn(BG_CONTEXT)

	if err != nil {
		log.Panicf("Error getting database connection %v\n", err)
	}

	return conn
}

func BeginTransaction() (*sql.Tx, *sql.Conn) {
	conn := GetDBConnection()
	tx, err := conn.BeginTx(BG_CONTEXT, &SQL_TX_OPTIONS)

	if err != nil {
		log.Panicf("Error opening transaction %v\n", err)
	}

	return tx, conn
}

func RollbackTransaction(err error, tx *sql.Tx) {
	if err != nil {
		rollback_err := tx.Rollback()

		if rollback_err != nil {
			log.Panicf("Error rolling back transaction %v\n", rollback_err)
		}
	}
}

func CommitTransaction(tx *sql.Tx) {
	err := tx.Commit()

	if err != nil {
		log.Panicf("Error committing transaction %v\n", err)
	}
}

func EnrollInCourseQuery(tx *sql.Tx, course_id int, user_id int) error {
	query := `SELECT 1 FROM users_courses WHERE user_id = ? AND course_id = ?`

	isEnrolled := false

	err := tx.QueryRow(query, user_id, course_id).Scan(&isEnrolled)

	if err != nil && err != sql.ErrNoRows {
		return err
	}

	if isEnrolled {
		return nil
	}

	query = `INSERT INTO users_courses (course_id, user_id) VALUES (?, ?)`

	_, err = tx.Exec(query, course_id, user_id)

	if err != nil {
		return err
	}

	query = `
		SELECT f.id
		FROM frames f
		JOIN lectures l ON l.id = f.lecture_id
		JOIN courses_lectures cl ON cl.lecture_id = l.id
		WHERE cl.course_id = ?
	`

	rows, err := tx.Query(query, course_id)

	if err != nil {
		return err
	}

	defer rows.Close()

	for i := 0; rows.Next(); i++ {
		id := 0
		err = rows.Scan(&id)

		if err != nil {
			return err
		}

		_, err = tx.Exec("INSERT INTO users_frames (user_id, frame_id) VALUES (?, ?)", user_id, id)

		if err != nil {
			return err
		}
	}

	return nil
}

func InsertUserQuery(tx *sql.Tx, u User, role string, stripeId string) (int, error) {
	e_pass, err := bcrypt.GenerateFromPassword([]byte(u.Password), bcrypt.DefaultCost)

	if err != nil {
		return 0, err
	}

	query := `
		INSERT INTO users 
		(first_name, last_name, email, password, role_id, subscription_level_id) 
		VALUES (?, ?, ?, ?, (SELECT id FROM roles WHERE name = ?), (SELECT id FROM subscription_levels WHERE stripe_id = ?))
	`

	result, err := tx.ExecContext(BG_CONTEXT, query, u.FirstName, u.LastName, u.Email, e_pass, role, stripeId)

	if err != nil {
		return 0, err
	}

	user_id, err := result.LastInsertId()

	if err != nil {
		return 0, err
	}

	return int(user_id), nil
}

func GetUserByEmailQuery(tx *sql.Tx, email string) (User, error) {
	u := User{}

	query := `
		SELECT u.id, u.email, u.first_name, u.last_name, u.password, u.active, r.name, sl.stripe_id
		FROM users u
		LEFT JOIN roles r ON r.id = u.role_id
		LEFT JOIN subscription_levels sl ON sl.id = u.subscription_level_id
		WHERE u.email = ?
	`

	err := tx.
		QueryRowContext(BG_CONTEXT, query, email).
		Scan(&u.Id, &u.Email, &u.FirstName, &u.LastName, &u.Password, &u.Active, &u.Role, &u.SubscriptionStripeId)

	if err == sql.ErrNoRows {
		return User{}, nil
	} else if err != nil {
		return User{}, err
	}

	return u, nil
}

func GetAnnouncementQuery(tx *sql.Tx, id int) (Announcement, error) {
	query := `SELECT 
							id, 
							title, 
							announcement_text,
							STRFTIME('%Y-%m-%dT%R', starts_at) as starts_at_str, 
							STRFTIME('%Y-%m-%dT%R', ends_at) as ends_at_str, 
							never_expires
						FROM announcements
						WHERE id = ?`

	a := Announcement{}

	err := tx.QueryRowContext(BG_CONTEXT, query, id).
		Scan(&a.Id, &a.Title, &a.AnnouncementText, &a.StartsAt, &a.EndsAt, &a.NeverExpires)

	if err != nil {
		return Announcement{}, err
	}

	return a, nil
}

func GetAnnouncementsQuery(tx *sql.Tx) ([]Announcement, error) {
	query := `SELECT 
							id, 
							title, 
							SUBSTR(announcement_text, 1, 25) || '...' as preview,
							STRFTIME('%Y-%m-%dT%R', starts_at) as starts_at_str, 
							STRFTIME('%Y-%m-%dT%R', ends_at) as ends_at_str, 
							never_expires
						FROM announcements`

	rows, err := tx.QueryContext(BG_CONTEXT, query)

	if err != nil {
		return nil, err
	}

	announcements := make([]Announcement, 0);

	for ;rows.Next(); {
		a := Announcement{}

		err := rows.Scan(&a.Id, &a.Title, &a.AnnouncementText, &a.StartsAt, &a.EndsAt, &a.NeverExpires)

		if err != nil {
			return nil, err
		}

		announcements = append(announcements, a)
	}

	return announcements, nil
}

func GetUserByIdQuery(tx *sql.Tx, id int) (User, error) {
	u := User{}

	conn := GetDBConnection()
	defer conn.Close()

	query := `
		SELECT u.id, u.email, u.first_name, u.last_name, u.password, u.active, r.name
		FROM users u
		LEFT JOIN roles r ON r.id = u.role_id
		WHERE u.id = ?
	`

	err := conn.
		QueryRowContext(BG_CONTEXT, query, id).
		Scan(&u.Id, &u.Email, &u.FirstName, &u.LastName, &u.Password, &u.Active, &u.Role)

	if err != nil {
		return User{}, err
	}

	return u, nil
}

func ApplyCourseFilters(sqlParams []any, query string, cfo CourseFilterOptions) (string, []any) {
	var prefixes = [2]string{"WHERE", "AND"}
	var selectedPrefix = 0;

	if cfo.Purchased != nil {
		condition := fmt.Sprintf(` %v uc.id IS NOT NULL = ?`, prefixes[selectedPrefix])
		query = query + condition 
		sqlParams = append(sqlParams, cfo.Purchased)
		selectedPrefix = 1;
	} 

	if cfo.Published != nil {
		condition := fmt.Sprintf(` %v c.published = ?`, prefixes[selectedPrefix])
		sqlParams = append(sqlParams, cfo.Published)
		query = query + condition
		selectedPrefix = 1;
	}

	return query, sqlParams
}

func GetCoursesQuery(tx *sql.Tx, cfo CourseFilterOptions) (*[]Course, error) {
	query := `
		SELECT c.id, c.title, c.author, c.description, c.thumbnail_src, c.cost, 
		(uc.id IS NOT NULL) as purchased
		FROM courses c
		LEFT JOIN users_courses uc ON uc.course_id = c.id AND uc.user_id = ?
	` 

	sqlParams := make([]any, 0)
	sqlParams = append(sqlParams, cfo.UserId) 
	query, sqlParams = ApplyCourseFilters(sqlParams, query, cfo)

	rows, err := tx.QueryContext(BG_CONTEXT, query, sqlParams...)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	cs := make([]Course, 0)

	for i := 0; rows.Next(); i++ {
		c := Course{}

		rows.Scan(&c.Id, &c.Title, &c.Author, &c.Description, &c.ThumbnailSrc, &c.Cost, &c.Purchased)
		cs = append(cs, c)
	}

	return &cs, nil
}

func GetCourseQuery(tx *sql.Tx, courseId int, userId int) (Course, error) {
	if courseId == 0 {
		return Course{}, nil
	}

	query := `
		SELECT
			c.id, c.title, c.author, c.description, c.thumbnail_src, c.cost,
			EXISTS(SELECT 1 FROM users_courses WHERE user_id = ? AND course_id = ?) as purchased,
			l.id, l.title, l.description, cl.lecture_order,
		(SELECT COUNT(*) FROM users_frames uf
			LEFT JOIN frames f ON f.id = uf.frame_id
			WHERE f.lecture_id = l.id AND uf.user_id = ? AND uf.completion_status = TRUE) as completed_frame_count,
		(SELECT COUNT(*) FROM users_frames uf
			LEFT JOIN frames f ON f.id = uf.frame_id
			WHERE f.lecture_id = l.id AND uf.user_id = ?) as frame_count
		FROM courses c
		LEFT JOIN courses_lectures cl ON cl.course_id = c.id
		LEFT JOIN lectures l ON l.id = cl.lecture_id
		WHERE c.id = ? AND (l.archived = FALSE OR l.id IS NULL)
		ORDER BY cl.lecture_order;
	`

	rows, err := tx.QueryContext(BG_CONTEXT, query, userId, courseId, userId, userId, courseId)

	if err != nil {
		return Course{}, err
	}

	defer rows.Close()

	course := Course{}
	course.Lectures = make([]Lecture, 0)

	for i := 0; rows.Next(); i++ {
		var lecture Lecture

		rows.Scan(
			&course.Id,
			&course.Title,
			&course.Author,
			&course.Description,
			&course.ThumbnailSrc,
			&course.Cost,
			&course.Purchased,
			&lecture.Id,
			&lecture.Title,
			&lecture.Description,
			&lecture.LectureOrder,
			&lecture.CompletedFrameCount,
			&lecture.FrameCount,
		)

		if lecture.Id != 0 {
			course.Lectures = append(course.Lectures, lecture)
		}
	}

	if len(course.Lectures) > 0 {
		course.Lectures[0].FirstLecture = true
		course.Lectures[len(course.Lectures)-1].LastLecture = true
	}

	return course, nil
}

func GetMediaFrameQuery(tx *sql.Tx, f Frame) (MediaFrame, error) {
	if f.Id == 0 {
		return MediaFrame{}, nil
	}

	mf := MediaFrame{}

	query := `
		SELECT mf.id, mf.video_src 
		FROM media_frames mf 
		WHERE frame_id = ?
	`
	err := tx.QueryRowContext(BG_CONTEXT, query, f.Id).
		Scan(&mf.Id, &mf.VideoSrc)

	if err != nil {
		return MediaFrame{}, err
	}

	return mf, nil
}

func GetQuestionsAndAnswersFrameQuery(tx *sql.Tx, f Frame) (QuestionsAndAnswersFrame, error) {
	if f.Id == 0 {
		return QuestionsAndAnswersFrame{}, nil
	}

	qaf := QuestionsAndAnswersFrame{}

	query := `
		SELECT qafs.Id 
		FROM q_and_a_frames qafs 
		WHERE qafs.frame_id = ?
	`
	err := tx.QueryRowContext(BG_CONTEXT, query, f.Id).
		Scan(&qaf.Id)

	if err != nil {
		return qaf, err
	}

	return qaf, nil
}

func UpdateUserFrameQuery(tx *sql.Tx, frameId int, userId int, completionStatus bool) error {
	query := `
		UPDATE users_frames 
		SET completion_status = ? 
		WHERE user_id = ? AND frame_id = ?
	`
	_, err := tx.ExecContext(BG_CONTEXT, query, completionStatus, userId, frameId)

	if err != nil {
		return err
	}

	return nil
}

func GetFramesByType(tx *sql.Tx, frameType string) (*[]Frame, error) {
	query := `
		SELECT DISTINCT f.id, f.title, f.type, f.lecture_id
		FROM frames f
		LEFT JOIN users_frames uf on f.id = uf.frame_id
		WHERE f.type = ?
	`

	rows, err := tx.QueryContext(BG_CONTEXT, query, frameType)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	fs := make([]Frame, 0)

	for i := 0; rows.Next(); i++ {
		f := Frame{}
		rows.Scan(&f.Id, &f.Title, &f.Type, &f.LectureId)
		fs = append(fs, f)
	}

	return &fs, nil
}

func ApplyForumFilters(sqlParams []any, query string, ffo ForumFilterOptions) (string, []any) {
	var prefixes = [2]string{"WHERE", "AND"}
	var selectedPrefix = 0;

	if ffo.ThreadType == THREAD_TYPE_GENERAL {
		query = query + fmt.Sprintf(` %v t.frame_id = 0`, prefixes[selectedPrefix]) 
		selectedPrefix = 1;
	} else {
		query = query + fmt.Sprintf(`%v t.frame_id != 0`, prefixes[selectedPrefix]) 
		selectedPrefix = 1;
	}

	if len(ffo.QueryString) > 0 {
		query = query + fmt.Sprintf(` %v p.text LIKE ?`, prefixes[selectedPrefix]) 
		sqlParams = append(sqlParams, "%" +ffo.QueryString+"%")
		selectedPrefix = 1;
	}

	if ffo.QuestionId > 0 {
		query = query + fmt.Sprintf(` %v f.id = ?`, prefixes[selectedPrefix]) 
		sqlParams = append(sqlParams, ffo.QuestionId)
		selectedPrefix = 1;
	}

	if ffo.CourseId > 0 {
		query = query + fmt.Sprintf(` %v EXISTS (SELECT 1 FROM courses_lectures cl WHERE cl.lecture_id = f.lecture_id AND cl.course_id = ?)`, prefixes[selectedPrefix])
		sqlParams = append(sqlParams, ffo.CourseId)
		selectedPrefix = 1;
	}

	return query, sqlParams
}

func ApplyForumSorting(query string, ffo ForumFilterOptions) string {
	if len(ffo.SortBy) < 1 {
		return query
	}

	switch ffo.SortBy {
		case NEW:
			query = query + " ORDER BY t.created_at DESC"
		case OLD:
			query = query + " ORDER BY t.created_at ASC"
		case POPULAR:
			query = query + " ORDER BY rc.reply_count DESC"
		case UNDER_THE_RADAR:
			query = query + " ORDER BY rc.reply_count ASC"
		default:
			query = query + " ORDER BY t.created_at DESC"
	}


	return query 
}

func GetThreadsQuery(tx *sql.Tx, ffo ForumFilterOptions) (*[]Thread, error) {
	query := `
		SELECT t.id,
					 IFNULL(t.title, ''),
					 IFNULL(t.frame_id, 0),
					 IFNULL(l.id, 0),
					 IFNULL(f.title, ''),
					 IFNULL((SELECT c.title FROM courses_lectures cl JOIN courses c ON c.id = cl.course_id WHERE cl.lecture_id = f.lecture_id ORDER BY cl.course_id LIMIT 1), ''),
					 IFNULL((SELECT cl.course_id FROM courses_lectures cl WHERE cl.lecture_id = f.lecture_id ORDER BY cl.course_id LIMIT 1), 0),
					 COALESCE(rc.reply_count, 0) as reply_count,
					 SUBSTR(p.text, 1, 100) || '...' as first_post_text,
					 IFNULL((SELECT uf.completion_status
							FROM users_frames uf
							WHERE uf.frame_id = t.frame_id
							AND uf.user_id = ?), 0) as completed_by_user
		FROM threads t
		LEFT JOIN (
			SELECT prc.thread_id, COUNT(*) as reply_count
			FROM posts prc
			WHERE prc.status = 'published'
			GROUP BY prc.thread_id
		) rc ON rc.thread_id = t.id
		INNER JOIN (
			SELECT MIN(pi.id) as first_post_id, pi.thread_id
			FROM posts pi
			WHERE pi.status = 'published'
			GROUP BY pi.thread_id
	  ) fp ON fp.thread_id = t.id
		INNER JOIN posts p ON p.id = fp.first_post_id
		LEFT JOIN frames f ON f.id = t.frame_id
		LEFT JOIN lectures l ON l.id = f.lecture_id
	`

	sqlParams := make([]any, 0)
	sqlParams = append(sqlParams, ffo.UserId)

	query, sqlParams = ApplyForumFilters(sqlParams, query, ffo)
	query = ApplyForumSorting(query, ffo)

	query = query + " LIMIT ?" 
	sqlParams = append(sqlParams, ffo.PerPage)

	if ffo.Page > 1 {
		query = query + " OFFSET ?" 
		sqlParams = append(sqlParams, ffo.PerPage * (ffo.Page - 1))
	}
	
	rows, err := tx.QueryContext(BG_CONTEXT, query, sqlParams...)

	if err != nil {
		return nil, err
	}

	defer rows.Close();

	tl := make([]Thread, 0)

	for i := 0; rows.Next(); i++ {
		t := Thread{}
		err = rows.Scan(&t.Id, &t.Title, &t.FrameId, &t.LectureId, &t.QuestionText, &t.CourseTitle, &t.CourseId, &t.ReplyCount, &t.FirstPostText, &t.CompletedByUser)

		if err != nil {
			return nil, err
		}

		tl = append(tl, t)
	}

	if err := rows.Err(); err != nil {
    return nil, err
}

	return &tl, nil
}

func GetLastThreadPageQuery(tx *sql.Tx, ffo ForumFilterOptions) (int, error) {
	query := `
		SELECT count(DISTINCT t.id) / ?
		FROM threads t
		LEFT JOIN frames f ON f.id = t.frame_id
		LEFT JOIN users_frames uf ON uf.frame_id = f.id
		LEFT JOIN lectures l ON l.id = f.lecture_id
		LEFT JOIN posts p ON t.id = p.thread_id
	`

	var lastPage int

	var sqlParams []any
	sqlParams = append(sqlParams, ffo.PerPage)
	query, sqlParams = ApplyForumFilters(sqlParams, query, ffo)

	err := tx.QueryRow(query, sqlParams...).Scan(&lastPage)

	if err != nil {
		return 0, err
	}

	if lastPage == 0 {
		lastPage++
	}

	return lastPage, nil 
}

func GetThreadQuery(tx *sql.Tx, threadId int) (*Thread, error) {
	if threadId == 0 {
		return nil, nil
	}

	query := `
		SELECT t.id, p.id, p.text, p.thread_id, u.id, u.email
		FROM threads t 
		LEFT JOIN posts p ON p.thread_id = t.id
		LEFT JOIN users u ON p.user_id = u.id
		WHERE t.id = ? AND p.status = ?
	`

	rows, err := tx.QueryContext(BG_CONTEXT, query, threadId, PUBLISHED)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	th := Thread{}
	th.Posts = make([]Post, 0)

	for rows.Next() {
		p := Post{}
		u := User{}
		rows.Scan(&th.Id, &p.Id, &p.Text, &p.ThreadId, &u.Id, &u.Email)
		p.User = u
		th.Posts = append(th.Posts, p)
	}

	return &th, nil
}

func InsertCourseQuery(tx *sql.Tx, c Course) (int64, error) {
	query := `
		INSERT INTO courses (title, owner_id, author, description, thumbnail_src, cost)
		VALUES (?, ?, ?, ?, ?, ?)
	`
	result, err := tx.Exec(query, c.Title, c.OwnerId, c.Author, c.Description, c.ThumbnailSrc, c.Cost)

	if err != nil {
		return 0, err
	}

	courseId, err := result.LastInsertId()

	if err != nil {
		return 0, err
	}

	return courseId, nil
}

func UpdateCourseQuery(tx *sql.Tx, c Course) error {
	query := `
		UPDATE courses 
		SET title = ?, owner_id = ?, author = ?, description = ?, thumbnail_src = ?, cost = ?
		WHERE id = ?
	`

	_, err := tx.Exec(query, c.Title, c.OwnerId, c.Author, c.Description, c.ThumbnailSrc, c.Cost, c.Id)

	if err != nil {
		return err
	}

	return nil
}

func GetEligibleOwnersQuery(tx *sql.Tx, userId int, userRole string) (*[]User, error) {
	eligibleOwners := make([]User, 0)

	query := `
		SELECT u.id, u.email, u.first_name, u.last_name 
		FROM users u 
		LEFT JOIN roles r 
		ON u.role_id = r.id
	`

	var rows *sql.Rows
	var err error

	if userRole == AdminRole {
		query = query + ` WHERE r.name  = ? OR r.name = ?;`
		rows, err = tx.QueryContext(BG_CONTEXT, query, ProfessorRole, AdminRole)
	} else {
		query = query + ` WHERE u.id = ?;`
		rows, err = tx.QueryContext(BG_CONTEXT, query, userId)
	}

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	for rows.Next() {
		u := User{}
		err = rows.Scan(&u.Id, &u.Email, &u.FirstName, &u.LastName)

		if err != nil {
			return nil, err
		}

		eligibleOwners = append(eligibleOwners, u)
	}

	return &eligibleOwners, nil
}

func InsertLectureQuery(tx *sql.Tx, lecture Lecture) (Lecture, error) {
	query := `
		INSERT INTO lectures (title, description)
		VALUES (?, ?);
	`

	result, err := tx.ExecContext(BG_CONTEXT, query, lecture.Title, lecture.Description)

	if err != nil {
		return Lecture{}, err
	}

	lectureId, err := result.LastInsertId()

	if err != nil {
		return Lecture{}, err
	}

	lecture.Id = int(lectureId)
	return lecture, nil
}

func UpdateLectureQuery(tx *sql.Tx, lecture Lecture) (Lecture, error) {
	query := `
		UPDATE lectures
		SET title = ?, description = ?
		WHERE id = ?
	`

	_, err := tx.ExecContext(BG_CONTEXT, query, lecture.Title, lecture.Description, lecture.Id)

	if err != nil {
		return Lecture{}, err
	}

	return lecture, nil
}

// GetLecturesQuery returns every non-archived lecture along with its frame count.
// Used to populate the Lecture Builder selector and the Course Builder picker.
func GetLecturesQuery(tx *sql.Tx) (*[]Lecture, error) {
	query := `
		SELECT l.id, l.title, l.description,
			(SELECT COUNT(*) FROM frames f WHERE f.lecture_id = l.id AND f.archived = FALSE) as frame_count
		FROM lectures l
		WHERE l.archived = FALSE
		ORDER BY l.title
	`

	rows, err := tx.QueryContext(BG_CONTEXT, query)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	lectures := make([]Lecture, 0)

	for rows.Next() {
		l := Lecture{}
		err = rows.Scan(&l.Id, &l.Title, &l.Description, &l.FrameCount)

		if err != nil {
			return nil, err
		}

		lectures = append(lectures, l)
	}

	return &lectures, nil
}

// GetLecturesForUserQuery lists non-archived lectures for the Course/Lecture
// store and the My Lectures view. When purchased is true it returns lectures the
// user owns (a users_lectures row); when false it returns the rest (the store).
func GetLecturesForUserQuery(tx *sql.Tx, userId int, purchased bool) (*[]Lecture, error) {
	query := `
		SELECT l.id, l.title, l.description, (ul.id IS NOT NULL) as purchased,
			(SELECT COUNT(*) FROM frames f WHERE f.lecture_id = l.id AND f.archived = FALSE) as frame_count
		FROM lectures l
		LEFT JOIN users_lectures ul ON ul.lecture_id = l.id AND ul.user_id = ?
		WHERE l.archived = FALSE AND (ul.id IS NOT NULL) = ?
		ORDER BY l.title
	`

	rows, err := tx.QueryContext(BG_CONTEXT, query, userId, purchased)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	lectures := make([]Lecture, 0)

	for rows.Next() {
		l := Lecture{}
		err = rows.Scan(&l.Id, &l.Title, &l.Description, &l.Purchased, &l.FrameCount)

		if err != nil {
			return nil, err
		}

		lectures = append(lectures, l)
	}

	return &lectures, nil
}

// GetUserLectureQuery returns a single lecture with the user's ownership flag and
// frame count, used to re-render a lecture row after purchase.
func GetUserLectureQuery(tx *sql.Tx, lectureId int, userId int) (Lecture, error) {
	query := `
		SELECT l.id, l.title, l.description, (ul.id IS NOT NULL) as purchased,
			(SELECT COUNT(*) FROM frames f WHERE f.lecture_id = l.id AND f.archived = FALSE) as frame_count
		FROM lectures l
		LEFT JOIN users_lectures ul ON ul.lecture_id = l.id AND ul.user_id = ?
		WHERE l.id = ?
	`

	l := Lecture{}
	err := tx.QueryRowContext(BG_CONTEXT, query, userId, lectureId).
		Scan(&l.Id, &l.Title, &l.Description, &l.Purchased, &l.FrameCount)

	if err != nil {
		return Lecture{}, err
	}

	return l, nil
}

// EnrollInLectureQuery records lecture ownership and backfills the user's frame
// progress rows for that lecture. Idempotent: re-enrolling is a no-op and frames
// already present (e.g. from a course that shares the lecture) are not
// duplicated.
func EnrollInLectureQuery(tx *sql.Tx, lectureId int, userId int) error {
	owned := false
	err := tx.QueryRow(`SELECT 1 FROM users_lectures WHERE user_id = ? AND lecture_id = ?`, userId, lectureId).Scan(&owned)

	if err != nil && err != sql.ErrNoRows {
		return err
	}

	if owned {
		return nil
	}

	_, err = tx.Exec(`INSERT INTO users_lectures (user_id, lecture_id) VALUES (?, ?)`, userId, lectureId)

	if err != nil {
		return err
	}

	_, err = tx.Exec(`
		INSERT INTO users_frames (user_id, frame_id)
		SELECT ?, f.id FROM frames f
		WHERE f.lecture_id = ? AND f.archived = FALSE
		AND NOT EXISTS (SELECT 1 FROM users_frames uf WHERE uf.user_id = ? AND uf.frame_id = f.id)
	`, userId, lectureId, userId)

	return err
}

// SearchLecturesQuery returns lectures whose title matches the search term,
// including archived lectures. An empty term returns every lecture. Backs the
// Lecture Builder search bar.
func SearchLecturesQuery(tx *sql.Tx, search string) (*[]Lecture, error) {
	query := `
		SELECT l.id, l.title, l.description, l.archived,
			(SELECT COUNT(*) FROM frames f WHERE f.lecture_id = l.id AND f.archived = FALSE) as frame_count
		FROM lectures l
		WHERE l.title LIKE ?
		ORDER BY l.archived, l.title
	`

	rows, err := tx.QueryContext(BG_CONTEXT, query, "%"+search+"%")

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	lectures := make([]Lecture, 0)

	for rows.Next() {
		l := Lecture{}
		err = rows.Scan(&l.Id, &l.Title, &l.Description, &l.Archived, &l.FrameCount)

		if err != nil {
			return nil, err
		}

		lectures = append(lectures, l)
	}

	return &lectures, nil
}

// SearchCoursesQuery returns courses whose title matches the search term. An
// empty term returns every course. Backs the Course Builder search bar.
func SearchCoursesQuery(tx *sql.Tx, search string) (*[]Course, error) {
	query := `
		SELECT c.id, c.title
		FROM courses c
		WHERE c.title LIKE ?
		ORDER BY c.title
	`

	rows, err := tx.QueryContext(BG_CONTEXT, query, "%"+search+"%")

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	courses := make([]Course, 0)

	for rows.Next() {
		c := Course{}
		err = rows.Scan(&c.Id, &c.Title)

		if err != nil {
			return nil, err
		}

		courses = append(courses, c)
	}

	return &courses, nil
}

// InsertCourseLectureQuery packages a lecture into a course, appending it after
// any lectures already attached. Re-adding an existing lecture is a no-op.
func InsertCourseLectureQuery(tx *sql.Tx, courseId int, lectureId int) error {
	query := `
		INSERT INTO courses_lectures (course_id, lecture_id, lecture_order)
		VALUES (?, ?, (SELECT IFNULL(MAX(lecture_order), 0) + 1 FROM courses_lectures WHERE course_id = ?))
		ON CONFLICT(course_id, lecture_id) DO NOTHING;
	`

	_, err := tx.ExecContext(BG_CONTEXT, query, courseId, lectureId, courseId)

	return err
}

func RemoveCourseLectureQuery(tx *sql.Tx, courseId int, lectureId int) error {
	query := `DELETE FROM courses_lectures WHERE course_id = ? AND lecture_id = ?`

	_, err := tx.ExecContext(BG_CONTEXT, query, courseId, lectureId)

	return err
}

// MoveCourseLectureQuery swaps a lecture's position with its neighbour in the
// given direction ("up" toward the front, "down" toward the back) by exchanging
// their lecture_order values within the course. Neighbours are found by order
// adjacency rather than lecture_order +/- 1, so it is safe even if the ordering
// has gaps. Moving past the boundary (first lecture up, last lecture down) is a
// no-op.
func MoveCourseLectureQuery(tx *sql.Tx, courseId int, lectureId int, direction string) error {
	var neighbourQuery string

	switch direction {
	case "up":
		neighbourQuery = `
			SELECT lecture_id, lecture_order FROM courses_lectures
			WHERE course_id = ? AND lecture_order < ?
			ORDER BY lecture_order DESC
			LIMIT 1
		`
	case "down":
		neighbourQuery = `
			SELECT lecture_id, lecture_order FROM courses_lectures
			WHERE course_id = ? AND lecture_order > ?
			ORDER BY lecture_order ASC
			LIMIT 1
		`
	default:
		return errors.New("direction must be 'up' or 'down'")
	}

	var currentOrder int
	err := tx.QueryRowContext(BG_CONTEXT,
		`SELECT lecture_order FROM courses_lectures WHERE course_id = ? AND lecture_id = ?`,
		courseId, lectureId).Scan(&currentOrder)

	if err != nil {
		return err
	}

	var neighbourId, neighbourOrder int
	err = tx.QueryRowContext(BG_CONTEXT, neighbourQuery, courseId, currentOrder).
		Scan(&neighbourId, &neighbourOrder)

	if err == sql.ErrNoRows {
		// Already at the boundary; nothing to swap.
		return nil
	} else if err != nil {
		return err
	}

	update := `UPDATE courses_lectures SET lecture_order = ? WHERE course_id = ? AND lecture_id = ?`

	_, err = tx.ExecContext(BG_CONTEXT, update, neighbourOrder, courseId, lectureId)

	if err != nil {
		return err
	}

	_, err = tx.ExecContext(BG_CONTEXT, update, currentOrder, courseId, neighbourId)

	return err
}

// InsertUsersFramesForCourseLectureQuery backfills progress rows for every user
// already enrolled in the course, for every frame of the newly attached lecture.
func InsertUsersFramesForCourseLectureQuery(tx *sql.Tx, courseId int, lectureId int) error {
	query := `
		INSERT INTO users_frames (user_id, frame_id)
		SELECT uc.user_id, f.id
		FROM users_courses uc
		CROSS JOIN frames f
		WHERE uc.course_id = ?
		  AND f.lecture_id = ?
		  AND f.archived = FALSE
		  AND NOT EXISTS (
				SELECT 1 FROM users_frames uf
				WHERE uf.user_id = uc.user_id AND uf.frame_id = f.id
		  )
	`

	_, err := tx.ExecContext(BG_CONTEXT, query, courseId, lectureId)

	return err
}

func DeleteFrameQuery(tx *sql.Tx, frameId int) error {
	if frameId == 0 {
		return errors.New("frameId required but not present")
	}

	query := `
		UPDATE frames 
		SET archived = true, frame_order = 0 
		WHERE id = ?
	`
	_, err := tx.Exec(query, frameId)

	if err != nil {
		return err
	}

	return nil
}

func ResetFrameOrderForLectureQuery(tx *sql.Tx, lectureId int) error {
	if lectureId == 0 {
		return errors.New("lectureId is required but not present")
	}

	query := `
		SELECT f.id FROM frames f
		LEFT JOIN lectures l ON l.id = f.lecture_id
		WHERE l.id = ? AND f.archived = false
		ORDER BY f.frame_order ASC
	`

	rows, err := tx.Query(query, lectureId)

	if err != nil {
		return err
	}

	for i := 0; rows.Next(); i++ {
		frameId := 0
		rows.Scan(&frameId)

		_, err := tx.Exec(`UPDATE frames SET frame_order = ? WHERE id = ?`, i+1, frameId)

		if err != nil {
			return err
		}
	}

	return nil
}

func GetLectureQuery(tx *sql.Tx, lectureId int) (Lecture, error) {
	if lectureId == 0 {
		return Lecture{}, nil
	}

	lecture := Lecture{}
	lecture.Frames = make([]Frame, 0)

	query := `
		 SELECT l.id,
						l.title,
						l.description,
		 				IFNULL(f.id, 0),
						IFNULL(f.title, ''),
						IFNULL(f.type, ''),
						IFNULL(f.lecture_id, 0),
						IFNULL(f.archived, FALSE) as is_archived
		 FROM lectures l
		 LEFT JOIN frames f ON f.lecture_id = l.id
		 WHERE l.id = ? AND is_archived = FALSE
		 ORDER BY f.frame_order ASC
	`

	rows, err := tx.QueryContext(BG_CONTEXT, query, lectureId)

	if err != nil {
		return Lecture{}, err
	}

	for rows.Next() {
		f := Frame{}
		err = rows.Scan(&lecture.Id, &lecture.Title, &lecture.Description, &f.Id, &f.Title, &f.Type, &f.LectureId, &f.Archived)

		if err != nil {
			return Lecture{}, err
		}

		if f.Id != 0 {
			lecture.Frames = append(lecture.Frames, f)
		}
	}

	return lecture, nil
}

func DeleteLectureQuery(tx *sql.Tx, lectureId int) error {
	query := `
		UPDATE lectures
		SET archived = true
		WHERE id = ?
	`
	_, err := tx.ExecContext(BG_CONTEXT, query, lectureId)

	if err != nil {
		return err
	}

	_, err = tx.ExecContext(BG_CONTEXT, `DELETE FROM courses_lectures WHERE lecture_id = ?`, lectureId)

	if err != nil {
		return err
	}

	return nil
}

func GetFrameByLectureIdAndFrameOrderQuery(tx *sql.Tx, lectureId int, frameOrder int, userId int) (Frame, error) {
	if lectureId == 0 {
		return Frame{}, errors.New("lectureId is required, but not provided")
	}
	if frameOrder == 0 {
		return Frame{}, errors.New("frameOrder is required, but not provided")
	}
	if userId == 0 {
		return Frame{}, errors.New("userId is required, but not provided")
	}

	query := `
		 SELECT f.id, f.title, f.type, f.frame_order, f.lecture_id, uf.completion_status,
		 (SELECT max(if.frame_order) = f.frame_order
				FROM frames if
				WHERE if.lecture_id = f.lecture_id) as lastFrame
		FROM frames f
		LEFT JOIN users_frames uf on f.id = uf.frame_id
		WHERE f.lecture_id = ? AND f.frame_order = ? AND uf.user_id = ?
	`

	f := Frame{}

	err := tx.QueryRowContext(BG_CONTEXT, query, lectureId, frameOrder, userId).
		Scan(&f.Id, &f.Title, &f.Type, &f.FrameOrder, &f.LectureId, &f.UserCompletedFrame, &f.LastFrame)

	if err != nil {
		return Frame{}, err
	}

	f, err = AppendFrameTypeQuery(tx, f)

	if err != nil {
		return Frame{}, err
	}

	return f, nil
}

func AppendFrameTypeQuery(tx *sql.Tx, f Frame) (Frame, error) {
	var err error

	switch f.Type {
	case Media:
		f.MediaFrame, err = GetMediaFrameQuery(tx, f)
	case QuestionsAndAnswers:
		f.QuestionsAndAnswersFrame, err = GetQuestionsAndAnswersFrameQuery(tx, f)
	default:
		return Frame{}, errors.New("Unknown frame type.")
	}

	if err != nil {
		return Frame{}, err
	}

	return f, nil
}

func GetFrameByIdQuery(tx *sql.Tx, frameId int) (Frame, error) {
	if frameId == 0 {
		return Frame{}, nil
	}

	query := `
		SELECT f.id, f.title, f.type, f.lecture_id, f.frame_order
		FROM frames f
		WHERE f.id = ?
	`
	f := Frame{}

	err := tx.QueryRowContext(BG_CONTEXT, query, frameId).
		Scan(&f.Id, &f.Title, &f.Type, &f.LectureId, &f.FrameOrder)

	if err != nil {
		return Frame{}, err
	}

	f, err = AppendFrameTypeQuery(tx, f)

	if err != nil {
		return Frame{}, err
	}

	return f, nil
}

func InsertFrameQuery(tx *sql.Tx, f Frame) (Frame, error) {
	query := `
		INSERT INTO frames (title, type, lecture_id, frame_order)
		VALUES (?, ?, ?, (SELECT IFNULL(MAX(f.frame_order), 0) + 1 FROM frames f WHERE f.lecture_id = ?));
	`
	result, err := tx.Exec(query, f.Title, f.Type, f.LectureId, f.LectureId)

	if err != nil {
		return Frame{}, err
	}

	frameId, err := result.LastInsertId()
	f.Id = int(frameId)

	if err != nil {
		return Frame{}, err
	}

	return f, nil
}

func InsertMediaFrameQuery(tx *sql.Tx, mf MediaFrame, frameId int) (MediaFrame, error) {
	query := `
		INSERT INTO media_frames (video_src, frame_id) 
		VALUES (?, ?)
	`
	result, err := tx.Exec(query, mf.VideoSrc, frameId)

	if err != nil {
		return MediaFrame{}, err
	}

	mfId, err := result.LastInsertId()

	if err != nil {
		return MediaFrame{}, err
	}

	mf.Id = int(mfId)

	return mf, nil
}

func InsertQuestionsAndAnswersFrameQuery(tx *sql.Tx, qaf QuestionsAndAnswersFrame, frameId int) (QuestionsAndAnswersFrame, error) {
	query := `
		INSERT INTO q_and_a_frames (frame_id) 
		VALUES (?)
	`
	result, err := tx.Exec(query, frameId)

	if err != nil {
		return QuestionsAndAnswersFrame{}, err
	}

	qafId, err := result.LastInsertId()

	if err != nil {
		return QuestionsAndAnswersFrame{}, err
	}

	qaf.Id = int(qafId)
	return qaf, nil
}

func InsertUsersFramesForFrameQuery(tx *sql.Tx, f Frame) error {
	query := `
		SELECT DISTINCT uc.user_id
		FROM users_courses uc
		JOIN courses_lectures cl ON cl.course_id = uc.course_id
		WHERE cl.lecture_id = ?
	`

	users, err := tx.Query(query, f.LectureId)

	if err != nil {
		return err
	}

	for users.Next() {
		var userId int
		users.Scan(&userId)

		query := `
			INSERT INTO users_frames (user_id, frame_id) 
			VALUES (?, ?)
		`
		_, err = tx.Exec(query, userId, f.Id)

		if err != nil {
			return err
		}
	}

	return nil
}

func UpdateFrameQuery(tx *sql.Tx, frameId int, updateF Frame) error {
	query := `
		UPDATE frames 
		SET title = ? 
		WHERE id = ?
	`
	_, err := tx.ExecContext(BG_CONTEXT, query, updateF.Title, frameId)

	if err != nil {
		return err
	}

	return nil
}

func UpdateMediaFrameQuery(tx *sql.Tx, frameId int, updateMf MediaFrame) error {
	query := `
		UPDATE media_frames
		SET video_src = ?
		WHERE frame_id = ?
	`
	_, err := tx.ExecContext(BG_CONTEXT, query, updateMf.VideoSrc, frameId)

	if err != nil {
		return err
	}

	return nil
}

// GetImportedVideoSrcsQuery returns the set of media frame video srcs that are
// currently live. It backs idempotent YouTube imports: a video whose embed url 
// is already present is skipped rather than imported again.
func GetImportedVideoSrcsQuery(tx *sql.Tx) (map[string]bool, error) {
	query := `
		SELECT mf.video_src
		FROM media_frames mf
		JOIN frames f ON f.id = mf.frame_id
		JOIN lectures l ON l.id = f.lecture_id
	`

	rows, err := tx.QueryContext(BG_CONTEXT, query)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	srcs := make(map[string]bool)

	for rows.Next() {
		var src string

		if err := rows.Scan(&src); err != nil {
			return nil, err
		}

		srcs[src] = true
	}

	return srcs, nil
}

func GetPostByIdQuery(tx *sql.Tx, postId int) (Post, error) {
	query := `
		SELECT p.id, p.text, p.status, p.thread_id
		FROM posts p
		WHERE p.id = ?
	`

	var post Post

	err := tx.QueryRow(query, postId).Scan(&post.Id, &post.Text, &post.Status, &post.ThreadId)

	if err != nil {
		return Post{}, err
	}

	return post, nil
}

func UpdatePostQuery(tx *sql.Tx, postId int, text string, status string) error {
	validStatuses := []string { DRAFT, PUBLISHED }

	validStatus := slices.Contains(validStatuses, status)
	statusEmpty := len(status) < 1

	if !validStatus && !statusEmpty {
		return errors.New("Invalid post status")
	}

	sqlParams := make([]any, 0)

	query := `
		UPDATE posts 
		SET text = ?
	`

	sqlParams = append(sqlParams, text)

	if !statusEmpty {
		query = query + ", status = ?"
		sqlParams = append(sqlParams, status)
	}

	query = query + " WHERE id = ?;"

	sqlParams = append(sqlParams, postId)

	_, err := tx.Exec(query, sqlParams...)

	if err != nil {
		return err
	}

	return nil
}
func InsertPostQuery(tx *sql.Tx, text string, threadId int, userId int, status string) (int, error) {
	query := `
		INSERT INTO posts (text, thread_id, user_id, status) 
		VALUES (?,?,?, ?)
	`
	result, err := tx.Exec(query, text, threadId, userId, status)

	if err != nil {
		return 0, err
	}

	postId, err := result.LastInsertId()

	if err != nil {
		return 0, err
	}

	return int(postId), nil
}

func InsertThreadQuery(tx *sql.Tx, frameId int) (int, error) {
	query := `
		INSERT INTO threads (frame_id) 
		VALUES (?)
	`
	result, err := tx.Exec(query, frameId)

	if err != nil {
		return 0, err
	}

	threadId, err := result.LastInsertId()

	if err != nil {
		return 0, err
	}

	return int(threadId), nil
}

func GetPostByThreadUserAndStatusQuery(tx *sql.Tx, threadId int, userId int, status string) (Post, error) {
	query := `
		SELECT p.id, p.text, p.status, p.thread_id
		FROM posts p 	
		WHERE p.user_id = ?
		AND p.thread_id = ?
		AND p.status = ?
	`

	var p Post

	err := tx.QueryRow(query, userId, threadId, status).Scan(&p.Id, &p.Text, &p.Status, &p.ThreadId)

	if err == sql.ErrNoRows {
		return Post{}, nil 
	} else if err != nil {
		return Post{}, err
	}

	return p, nil
}

func CompletedFramesByTypeForUserQuery(tx *sql.Tx, frameType string, userId int) (int, error) {
	query := `
		SELECT count(*) 
		FROM users_frames uf 
		LEFT JOIN frames f ON f.id = uf.frame_id
		WHERE uf.user_id = ? AND uf.completion_status = 1
		AND f.type = ?
	`

	var n int

	err := tx.QueryRow(query, userId, frameType).Scan(&n)

	if err != nil {
		return 0, err
	}

	return n, err
}

// TO-DO (Sam): That the minimum ID of a users posts related to a particular frame 
// happens to be the users original post is a matter of convention. Another more 
// robust solution is required, but I am running out of time.
func GetOriginalPostForFrameAndUserQuery(tx *sql.Tx, frameId int, userId int) (Post, error) {
	query := `
		SELECT p.id, p.text, p.status, p.thread_id
		FROM posts p
		LEFT JOIN threads t ON t.id = p.thread_id
		LEFT JOIN frames f ON f.id = t.frame_id
		WHERE p.user_id = ? AND f.id = ?
		ORDER BY p.id ASC
		LIMIT 1
	`

	var p Post
	err := tx.QueryRow(query, userId, frameId).Scan(&p.Id, &p.Text, &p.Status, &p.ThreadId)

	if err == sql.ErrNoRows {
		return Post{}, nil
	} else if err != nil {
		return Post{}, err
	}

	return p, nil
}

func GetMostRecentDraftGeneralPostForUserQuery(tx *sql.Tx, userId int) (Post, error) {
	query := `
		SELECT p.id, IFNULL(t.title, ''), p.text, p.status, p.thread_id
		FROM posts p
		LEFT JOIN threads t ON t.id = p.thread_id
		WHERE p.user_id = ? 
		AND t.frame_id = 0 
	  AND p.status = 'draft'
		ORDER BY p.id DESC 
		LIMIT 1
	`

	var p Post

	err := tx.QueryRow(query, userId).Scan(&p.Id, &p.ThreadTitle, &p.Text, &p.Status, &p.ThreadId)

	if err == sql.ErrNoRows {
		return Post{}, nil
	} else if err != nil {
		return Post{}, err
	}

	return p, nil
}

func InsertAnnouncementQuery(tx *sql.Tx, 
	title string, 
	announcementText string, 
	startsAt time.Time, 
	endsAt time.Time, 
	neverExpires bool,
) (int, error) {
	query := `INSERT INTO 
						announcements (title, announcement_text, starts_at, ends_at, never_expires) 
						VALUES (?, ?, ?, ?, ?)`

	result, err := tx.Exec(query, title, announcementText, startsAt, endsAt, neverExpires)

	if err != nil {
		return 0, err
	}

	announcementId, err := result.LastInsertId()

	if err != nil {
		return 0, err
	}

	return int(announcementId), nil
}

func UpdateAnnouncementQuery(tx *sql.Tx, 
	id int,
	title string, 
	announcementText string, 
	startsAt time.Time, 
	endsAt time.Time, 
	neverExpires bool,
) error {
	query := `UPDATE
						announcements 
						SET title = ?, announcement_text = ?, starts_at = ?, ends_at = ?, never_expires = ?
						WHERE id = ?`

	_, err := tx.Exec(query, title, announcementText, startsAt, endsAt, neverExpires, id)

	if err != nil {
		return err
	}

	return nil
}

func InsertUsersAnnouncementsQuery(tx *sql.Tx, userId int, announcementId int) error {
	query := `INSERT INTO users_announcements (user_id, announcement_id) VALUES (?, ?)`

	_, err := tx.Exec(query, userId, announcementId)

	if err != nil {
		return err
	}

	return nil
}

func GetAllUserIdsQuery(tx *sql.Tx) (*[]int, error) {
	query := `SELECT id FROM users u` 

	userIds := make([]int, 0)

	rows, err := tx.Query(query)
	defer rows.Close()

	if err != nil {
		return nil, err
	}

	for ;rows.Next(); {	
		var tmp int

		err := rows.Scan(&tmp)

		if err != nil {
			return nil, err
		}

		userIds = append(userIds, tmp)
	}

	return &userIds, nil
}

func GetNextAnnouncementForUserQuery(tx *sql.Tx, userId int) (Announcement, error) {
	// To-Do (Sam): Until we support time zones we will defer to PST since that is where
	// Dave lives.
	query := `SELECT a.id, a.title, a.announcement_text 
						FROM users_announcements ua
						LEFT JOIN announcements a ON a.id = ua.announcement_id
						WHERE ua.user_id = ? 
						AND ((never_expires = 1 AND datetime(a.starts_at) < datetime('now', '-8 hours')) 
						OR (never_expires = 0 AND (datetime('now', '-8 hours') BETWEEN datetime(a.starts_at) AND datetime(a.ends_at))))	
						ORDER BY ua.id DESC
						LIMIT 1`

	var ann Announcement

	err := tx.QueryRow(query, userId).Scan(&ann.Id, &ann.Title, &ann.AnnouncementText)

	if err == sql.ErrNoRows {
		return Announcement{}, nil
	} else if err != nil {
		return Announcement{}, err
	}

	return ann, nil
}

func DeleteUserAnnouncementQuery(tx *sql.Tx, userId int, announcementId int) error {
	query := `DELETE FROM users_announcements WHERE user_id = ? AND announcement_id = ?`

	_, err := tx.Exec(query, userId, announcementId)

	if err != nil {
		return err
	}

	return nil
}

func DeleteAnnouncementQuery(tx *sql.Tx, announcementId int) error {
	query := `DELETE FROM announcements WHERE id = ?`

	_, err := tx.Exec(query, announcementId)

	if err != nil {
		return err
	}

	return nil
}

func InsertPasswordResetTokenQuery(tx *sql.Tx, userId int) (string, error) {
	uuid := uuid.New().String()

	query := `INSERT INTO password_reset_tokens (token, user_id) VALUES (?, ?)`

	_, err := tx.Exec(query, uuid, userId)

	if err != nil {
		return "", err
	}

	return uuid, nil
}

func GetPasswordResetTokenQuery(tx *sql.Tx, token string) (PasswordResetToken, error) {
	query := `SELECT prt.id, prt.token, u.email 
						FROM password_reset_tokens prt
						LEFT JOIN users u ON u.id = prt.user_id
						WHERE prt.token = ?
						AND datetime('now') < datetime(prt.created_at, '+15 minutes')`


	prt := PasswordResetToken{}
	
	err := tx.QueryRow(query, token).Scan(&prt.Id, &prt.Token, &prt.Email)

	if err != nil {
		return PasswordResetToken{}, err
	}

	return prt, nil
}

func DeletePasswordResetTokenQuery(tx *sql.Tx, id int) error {
	query := `DELETE from password_reset_tokens WHERE id = ?`

	_, err := tx.Exec(query, id)

	if err != nil {
		return err
	}

	return nil
}

func UpdatePasswordQuery(tx *sql.Tx, email string, password string) error {
	e_pass, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)

	if err != nil {
		return err
	}

	query := `UPDATE users SET password = ? WHERE email = ?`

	_, err = tx.Exec(query, e_pass, email)

	if err != nil {
		return err
	}

	return nil
}

func UpdatePasswordByIdQuery(tx *sql.Tx, id int, password string) error {
	e_pass, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)

	if err != nil {
		return err
	}

	query := `UPDATE users SET password = ? WHERE id = ?`

	_, err = tx.Exec(query, e_pass, id)

	if err != nil {
		return err
	}

	return nil
}

func UpdateUserSubscriptionLevelQuery(tx *sql.Tx, userId int, stripeId string) error {
	query := `UPDATE users SET subscription_level_id = (SELECT id FROM subscription_levels WHERE stripe_id = ?) WHERE id = ?`

	_, err := tx.Exec(query, stripeId, userId)

	if err != nil {
		return err
	}

	return nil
}

func ActivateUserQuery(tx *sql.Tx, userId int) error {
	query := `UPDATE users SET active = 1 WHERE id = ?`

	_, err := tx.Exec(query, userId)

	if err != nil {
		return err
	}

	return nil
}


func UserEnrolledInCourseQuery(tx *sql.Tx, userId int, courseId int) (bool, error) {
	query := `SELECT id FROM users_courses WHERE user_id = ? AND course_id = ?`

	var id int 

	err := tx.QueryRow(query, userId, courseId).Scan(&id)

	if err == sql.ErrNoRows {
		return false, nil
	} else if err != nil {
		return false, err
	}

	return true, nil
}

func PublishCourseQuery(tx *sql.Tx, courseId int) error {
	query := `UPDATE courses SET published = true WHERE id = ?`

	_, err := tx.Exec(query, courseId)

	if err != nil {
		return err
	}

	return nil
}

func UpdateThreadQuery(tx *sql.Tx, threadId int, title string) error {
	if len(title) < 1 {
		return nil
	}

	query := `UPDATE threads SET title = ? WHERE id = ?`

	_, err := tx.Exec(query, title, threadId)

	if err != nil {
		return err
	}

	return nil
}

func InsertAccountQuery(tx *sql.Tx, userId int) (int, error) {
	query := `INSERT INTO accounts (user_id) VALUES (?)` 

	result, err := tx.Exec(query, userId)

	if err != nil {
		return 0, err
	}

	resultId, err := result.LastInsertId()

	if err != nil {
		return 0, err
	}

	return int(resultId), nil
}

func UpdateAccountBalanceQuery(tx *sql.Tx, change int, userId int) error {
	query := `UPDATE accounts SET balance = balance + ? WHERE user_id = ?` 

	_, err := tx.Exec(query, change, userId)

	if err != nil {
		return err
	}

	return nil
}

func GetAccountBalanceQuery(tx *sql.Tx, userId int) (int, error) {
	query := `SELECT balance FROM accounts WHERE user_id = ?`

	var balance int

	err := tx.QueryRow(query, userId).Scan(&balance)

	if err != nil {
		return 0, err
	}

	return balance, nil
}

func InsertAccountTransactionQuery(tx *sql.Tx, userId int, amountChanged int, transactionType string) error {
	query := `INSERT INTO account_transactions (account_id, amount_changed, transaction_type_id) 
						VALUES (
						(SELECT id FROM accounts WHERE user_id = ?), 
						?, 
						(SELECT id FROM transaction_types WHERE transaction_type_name = ?)
						)`

	_, err := tx.Exec(query, userId, amountChanged, transactionType)

	if err != nil {
		return err
	}

	return nil
}


func GetCoinAmountForSubscriberLevelQuery(tx *sql.Tx, userId int) (int, error) {
	query := `SELECT monthly_coin_amt 
						FROM subscription_levels sl
						INNER JOIN users u ON u.subscription_level_id = sl.id AND u.id = ?`

	var amt int 

	err := tx.QueryRow(query, userId).Scan(&amt)

	if err != nil {
		return 0, err
	}

	return amt, nil 
}

func GetFreeCourseIdsQuery(tx *sql.Tx) ([]int, error) {
	query := `SELECT id  
						FROM courses 
						WHERE cost = 0`

	courseIds := make([]int, 0)

	rows, err := tx.Query(query)

	if err != nil {
		return make([]int, 0), err
	}

	for ;rows.Next(); {
		var courseId int
		err = rows.Scan(&courseId)

		if err != nil {
			return make([]int, 0), err
		}

		courseIds = append(courseIds, courseId)
	}

	return courseIds, nil 
}

