package main

import (
	"log"
	"tu/db"
	"tu/utils"
	"database/sql"
)

func Plato() db.Lecture {
	s := db.Lecture{
		Title:       "Plato",
		Description: "An introduction to Plato.",
	}

	fs := make([]db.Frame, 0)

	mf1 := db.MediaFrame{
		VideoSrc: "https://www.youtube.com/embed/L7X1T9Un6tM?si=uBEGDZwnxsUGqlqf",
	}

	f1 := db.Frame{
		Title:      "Introduction to Plato",
		Type:       db.Media,
		MediaFrame: mf1,
	}

	fs = append(fs, f1)

	f2 := db.Frame{
		Title:                    "What's the deal with Plato?",
		Type:                     db.QuestionsAndAnswers,
		QuestionsAndAnswersFrame: db.QuestionsAndAnswersFrame{},
	}

	fs = append(fs, f2)

	s.Frames = fs

	return s
}

func Aristotle() db.Lecture {
	s := db.Lecture{
		Title:       "Aristotle",
		Description: "An introduction to Aristotle.",
	}

	fs := make([]db.Frame, 0)

	f1 := db.Frame{
		Title: "Introduction to Aristotle",
		Type:  db.Media,
		MediaFrame: db.MediaFrame{
			VideoSrc: "https://www.youtube.com/embed/wAicUD7yxUk?si=BkSbosLTX9aPYjzr",
		},
	}

	fs = append(fs, f1)

	s.Frames = fs

	return s
}

func Aquinas() db.Lecture {
	s := db.Lecture{
		Title:       "Aquinas",
		Description: "An introduction to Aquinas.",
	}

	fs := make([]db.Frame, 0)

	f1 := db.Frame{
		Title: "Introduction to Aquinas",
		Type:  db.Media,
		MediaFrame: db.MediaFrame{
			VideoSrc: "https://www.youtube.com/embed/v2whXHW4YH8?si=gyas25NmXCkh-fgP",
		},
	}

	fs = append(fs, f1)

	s.Frames = fs

	return s
}

func Marsilius() db.Lecture {
	s := db.Lecture{
		Title:       "Marsilius",
		Description: "An introduction to Marsilius.",
	}

	fs := make([]db.Frame, 0)

	f1 := db.Frame{
		Title: "Introduction to Marsilius",
		Type:  db.Media,
		MediaFrame: db.MediaFrame{
			VideoSrc: "https://www.youtube.com/embed/OaXmsJOutcY?si=0AfG0_6exjpm3_P1",
		},
	}

	fs = append(fs, f1)

	s.Frames = fs

	return s
}

func Machiavelli() db.Lecture {
	s := db.Lecture{
		Title:       "Machiavelli",
		Description: "An introduction to Machiavelli.",
	}

	fs := make([]db.Frame, 0)

	f1 := db.Frame{
		Title: "Introduction to Machiavelli",
		Type:  db.Media,
		MediaFrame: db.MediaFrame{
			VideoSrc: "https://www.youtube.com/embed/ZnflGctLQAY?si=ueHEdvakflWjd9sc",
		},
	}

	fs = append(fs, f1)

	s.Frames = fs

	return s
}

func Hobbes() db.Lecture {
	s := db.Lecture{
		Title:       "Hobbes",
		Description: "An introduction to Hobbes.",
	}

	fs := make([]db.Frame, 0)

	f1 := db.Frame{
		Title: "Introduction to Hobbes",
		Type:  db.Media,
		MediaFrame: db.MediaFrame{
			VideoSrc: "https://www.youtube.com/embed/Ohv0OfWGSnI?si=B13Nku3VH3Ofp6zx",
		},
	}

	fs = append(fs, f1)

	s.Frames = fs

	return s
}

func PolySci101(ownerId int) db.Course {
	c := db.Course{
		Title:        "Political Science 101",
		OwnerId:      ownerId,
		Author:       "Benjamin Studebaker",
		Description:  "Introduction to political science.",
		ThumbnailSrc: "/images/pol_phil_101.png",
		Cost: 0,
	}

	steps := make([]db.Lecture, 0)
	steps = append(steps, Plato())
	steps = append(steps, Aristotle())
	steps = append(steps, Aquinas())
	steps = append(steps, Marsilius())
	steps = append(steps, Machiavelli())
	steps = append(steps, Hobbes())

	c.Lectures = steps

	return c
}

func ThreeCrises() db.Lecture {
	s := db.Lecture{
		Title:       "Three Crises",
		Description: "",
	}

	fs := make([]db.Frame, 0)

	f1 := db.Frame{
		Title: "Three Crises",
		Type:  db.Media,
		MediaFrame: db.MediaFrame{
			VideoSrc: "https://www.youtube.com/embed/kMar8H6v5IA?si=_qznWRs6JzKdnsHx",
		},
	}

	fs = append(fs, f1)

	f2 := db.Frame{
		Title:                    "What are the three crises?",
		Type:                     db.QuestionsAndAnswers,
		QuestionsAndAnswersFrame: db.QuestionsAndAnswersFrame{},
	}

	fs = append(fs, f2)

	s.Frames = fs

	return s
}

func TheVirtuousCircleVersusVisciousCycle() db.Lecture {
	s := db.Lecture{
		Title:       "The Virtuous Circle Versus Viscious Cycle",
		Description: "",
	}

	fs := make([]db.Frame, 0)

	f1 := db.Frame{
		Title: "Virtuous Circle & Viscious Cyclec",
		Type:  db.Media,
		MediaFrame: db.MediaFrame{
			VideoSrc: "https://www.youtube.com/embed/2JcrAco_0FU?si=pRd9VtDP9zpiwf8Y",
		},
	}

	fs = append(fs, f1)

	s.Frames = fs

	return s
}

func Retrovision() db.Lecture {
	s := db.Lecture{
		Title:       "Retrovision",
		Description: "",
	}

	fs := make([]db.Frame, 0)

	f1 := db.Frame{
		Title: "Retrovision",
		Type:  db.Media,
		MediaFrame: db.MediaFrame{
			VideoSrc: "https://www.youtube.com/embed/o5mEgrXxm1g?si=xI1TkucDGcxsBJ3g",
		},
	}

	fs = append(fs, f1)

	s.Frames = fs

	return s
}

func AsynchronousSimultaneity() db.Lecture {
	s := db.Lecture{
		Title:       "Asynchronous Simultaneity",
		Description: "",
	}

	fs := make([]db.Frame, 0)

	f1 := db.Frame{
		Title: "Asynchronous Simultaneity",
		Type:  db.Media,
		MediaFrame: db.MediaFrame{
			VideoSrc: "https://www.youtube.com/embed/ls7GkcA2OHI?si=7P-lPtNglWSHeVBu",
		},
	}

	fs = append(fs, f1)

	s.Frames = fs

	return s
}

func BeingInTheWorldPart1() db.Lecture {
	s := db.Lecture{
		Title:       "Being In The World Part 1",
		Description: "",
	}

	fs := make([]db.Frame, 0)

	f1 := db.Frame{
		Title: "Being In The World Part 1",
		Type:  db.Media,
		MediaFrame: db.MediaFrame{
			VideoSrc: "https://www.youtube.com/embed/yY3WiGSpM68?si=YNZir5XQ2a-P2czO",
		},
	}

	fs = append(fs, f1)

	s.Frames = fs

	return s
}

func BeingInTheWorldPart2() db.Lecture {
	s := db.Lecture{
		Title:       "Being In The World Part 2",
		Description: "",
	}

	fs := make([]db.Frame, 0)

	f1 := db.Frame{
		Title: "Being In The World Part 2",
		Type:  db.Media,
		MediaFrame: db.MediaFrame{
			VideoSrc: "https://www.youtube.com/embed/VMTAYeda9n0?si=_JyjfURaSwfYXx1L",
		},
	}

	fs = append(fs, f1)

	s.Frames = fs

	return s
}

func CoreConcepts(ownerId int) db.Course {
	c := db.Course{
		Title:        "Twelve Core Concepts And Fundamental Problems",
		OwnerId:      ownerId,
		Author:       "David McKerracher",
		Description:  "Introduction to Theory Underground",
		ThumbnailSrc: "/images/core_concepts.png",
		Cost: 1,
	}

	steps := make([]db.Lecture, 0)
	steps = append(steps, ThreeCrises())
	steps = append(steps, TheVirtuousCircleVersusVisciousCycle())
	steps = append(steps, Retrovision())
	steps = append(steps, AsynchronousSimultaneity())
	steps = append(steps, BeingInTheWorldPart1())
	steps = append(steps, BeingInTheWorldPart2())

	c.Lectures = steps

	return c
}

func Phusis() db.Lecture {
	s := db.Lecture{
		Title:       "Phusis",
		Description: "",
	}

	fs := make([]db.Frame, 0)

	f1 := db.Frame{
		Title: "Phusis",
		Type:  db.Media,
		MediaFrame: db.MediaFrame{
			VideoSrc: "https://www.youtube.com/embed/mLLJjYqnpFQ?si=6M6W5mYLm91DBuWs",
		},
	}

	fs = append(fs, f1)

	s.Frames = fs

	return s
}

func AtomsAndVoid() db.Lecture {
	s := db.Lecture{
		Title:       "Atoms And Void",
		Description: "",
	}

	fs := make([]db.Frame, 0)

	f1 := db.Frame{
		Title: "Atoms And Void",
		Type:  db.Media,
		MediaFrame: db.MediaFrame{
			VideoSrc: "https://www.youtube.com/embed/s-C4G7iJ5uw?si=bZR_3iMFqC09U0Hq",
		},
	}

	fs = append(fs, f1)

	s.Frames = fs

	return s
}

func MenentAndHarrington() db.Lecture {
	s := db.Lecture{
		Title:       "Menent And Harrington",
		Description: "",
	}

	fs := make([]db.Frame, 0)

	f1 := db.Frame{
		Title: "Menent And Harrington",
		Type:  db.Media,
		MediaFrame: db.MediaFrame{
			VideoSrc: "https://www.youtube.com/embed/rqyjOajLnGY?si=6HOWwreCgQck4-1P",
		},
	}

	fs = append(fs, f1)

	s.Frames = fs

	return s
}

func Spinoza() db.Lecture {
	s := db.Lecture{
		Title:       "Spinoza",
		Description: "",
	}

	fs := make([]db.Frame, 0)

	f1 := db.Frame{
		Title: "Spinoza",
		Type:  db.Media,
		MediaFrame: db.MediaFrame{
			VideoSrc: "https://www.youtube.com/embed/wtLAiy83IBw?si=nY8_MtDkrk0TyGsM",
		},
	}

	fs = append(fs, f1)

	s.Frames = fs

	return s
}

func Kant() db.Lecture {
	s := db.Lecture{
		Title:       "Kant",
		Description: "",
	}

	fs := make([]db.Frame, 0)

	f1 := db.Frame{
		Title: "Kant",
		Type:  db.Media,
		MediaFrame: db.MediaFrame{
			VideoSrc: "https://www.youtube.com/embed/dkOHmMj8sgc?si=2i9-PzKIQZbx6tD0",
		},
	}

	fs = append(fs, f1)

	s.Frames = fs

	return s
}

func Hegel() db.Lecture {
	s := db.Lecture{
		Title:       "Hegel",
		Description: "",
	}

	fs := make([]db.Frame, 0)

	f1 := db.Frame{
		Title: "Hegel",
		Type:  db.Media,
		MediaFrame: db.MediaFrame{
			VideoSrc: "https://www.youtube.com/embed/UJH8F9d__o4?si=UpFWvZFiHnFkgW4M",
		},
	}

	fs = append(fs, f1)

	s.Frames = fs

	return s
}

func PhilosophyOfNature(ownerId int) db.Course {
	c := db.Course{
		Title:        "Philosophy Of Nature",
		OwnerId:      ownerId,
		Author:       "Nina Powers",
		Description:  "Introduction to philosophy of nature",
		ThumbnailSrc: "/images/phil_of_nature.png",
		Cost: 1,
	}

	steps := make([]db.Lecture, 0)
	steps = append(steps, Phusis())
	steps = append(steps, AtomsAndVoid())
	steps = append(steps, MenentAndHarrington())
	steps = append(steps, Spinoza())
	steps = append(steps, Kant())
	steps = append(steps, Hegel())

	c.Lectures = steps

	return c
}

func InitCourses(ownerId int) []db.Course {
	cs := make([]db.Course, 0)
	cs = append(cs, PolySci101(ownerId))
	cs = append(cs, CoreConcepts(ownerId))
	cs = append(cs, PhilosophyOfNature(ownerId))
	return cs
}

func CreateCourses(tx *sql.Tx, ownerId int) error {
	cs := InitCourses(ownerId)

	for i := 0; i < len(cs); i++ {
		// Author each lecture (and its frames) independently, then package the
		// course out of the now-persisted lectures.
		for j := 0; j < len(cs[i].Lectures); j++ {
			lecture, err := db.CreateLecture(tx, cs[i].Lectures[j])

			if err != nil {
				return err
			}

			cs[i].Lectures[j] = lecture
		}

		id, err := db.CreateCourse(tx, cs[i])

		if err != nil {
			return err
		}

		err = db.PublishCourseQuery(tx, int(id))

		if err != nil {
			return err
		}
	}

	return nil
}

func main() {
	errs := make([]error, 0)
	defer utils.LogErrors("Seeding", &errs)

	log.Println("Starting seeding...")

	adminUser := db.User{FirstName: "Admin", LastName: "TU", Email: "admin@tu.com", Password: "under26"}
	professorUser := db.User{FirstName: "Professor", LastName: "TU", Email: "prof@tu.com", Password: "under26"}
	basicUser := db.User{FirstName: "Basic", LastName: "TU", Email: "basic@tu.com", Password: "under26"}

	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	adminUserId, err := db.CreateUser(tx, adminUser, db.AdminRole, db.PLATINUM)
	err = db.ActivateUserQuery(tx, adminUserId)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	profUserId, err := db.CreateUser(tx, professorUser, db.ProfessorRole, db.GOLD)
	err = db.ActivateUserQuery(tx, profUserId)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	err = CreateCourses(tx, profUserId)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	published := true

	cfo := db.CourseFilterOptions{
		Purchased: nil,
		Published: &published,
		UserId: 0,
	}

	cs, err := db.GetCoursesQuery(tx, cfo)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	for i := 0; i < len(*cs); i++ {
		log.Printf("Enrolling users in %v...\n", (*cs)[i].Title)

		err := db.EnrollInCourseQuery(tx, (*cs)[i].Id, adminUserId)

		if err != nil {
			errs = append(errs, err)
			db.RollbackTransaction(err, tx)
			return
		}

		err = db.EnrollInCourseQuery(tx, (*cs)[i].Id, profUserId)

		if err != nil {
			errs = append(errs, err)
			db.RollbackTransaction(err, tx)
			return
		}

		log.Printf("Finished enrolling users...\n")
	}

	basicUserId, err := db.CreateUser(tx, basicUser, db.BasicRole, db.SILVER)
	err = db.ActivateUserQuery(tx, basicUserId)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	ql, err := db.GetFramesByType(tx, db.QuestionsAndAnswers)

	if err != nil {
		errs = append(errs, err)
		db.RollbackTransaction(err, tx)
		return
	}

	log.Printf("Creating test threads...\n")
	for i := 0; i < 100 ; i++ {
		post, err := db.CreateThread(tx, LoremIpsum, (*ql)[0].Id, adminUserId, db.PUBLISHED)

		if i % 5 == 0 {
			for j := 0; j < 50; j++ {
				query := `
				INSERT INTO posts (text, thread_id, user_id, status) 
				VALUES (?,?,?,?)
				`
				_, err = tx.Exec(query, LoremIpsum, post.ThreadId, adminUserId, db.PUBLISHED)

				if err != nil {
					errs = append(errs, err)
					db.RollbackTransaction(err, tx)
					return
				}
			}
		}

		if err != nil {
			errs = append(errs, err)
			db.RollbackTransaction(err, tx)
			return
		}
	}

	db.CommitTransaction(tx)
	log.Println("Seeding complete!")
}
