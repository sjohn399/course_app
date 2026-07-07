package db

import (
	"database/sql"
)

// GetLectureOptions backs the Lecture Builder page: every existing lecture (for
// the selector) plus the lecture currently being edited (with its frames).
func GetLectureOptions(tx *sql.Tx, lectureId int) (*LectureOptions, error) {
	lectures, err := GetLecturesQuery(tx)

	if err != nil {
		return nil, err
	}

	lecture, err := GetLectureQuery(tx, lectureId)

	if err != nil {
		return nil, err
	}

	lo := LectureOptions{}
	lo.Lectures = *lectures
	lo.Lecture = lecture

	return &lo, nil
}

// CreateLecture inserts a lecture and all of its frames. A lecture is a
// standalone unit of content; it is later packaged into one or more courses via
// the courses_lectures join (see InsertCourseLectureQuery).
func CreateLecture(tx *sql.Tx, l Lecture) (Lecture, error) {
	l, err := InsertLectureQuery(tx, l)

	if err != nil {
		return Lecture{}, err
	}

	for i := 0; i < len(l.Frames); i++ {
		l.Frames[i].LectureId = l.Id
		l.Frames[i], err = CreateFrame(tx, l.Frames[i])

		if err != nil {
			return Lecture{}, err
		}
	}

	return l, nil
}

// ImportLectures inserts a batch of lectures (e.g. sourced from a YouTube
// playlist), each together with its frames. The import is idempotent: a lecture
// whose media frame video src is already present (or repeated within this batch)
// is skipped, so the same playlist can be re-imported without creating
// duplicates. It returns the number of lectures actually inserted.
func ImportLectures(tx *sql.Tx, lectures []Lecture) (int, error) {
	existing, err := GetImportedVideoSrcsQuery(tx)

	if err != nil {
		return 0, err
	}

	count := 0

	for i := range lectures {
		src := importVideoSrc(lectures[i])

		if src != "" && existing[src] {
			continue
		}

		_, err := CreateLecture(tx, lectures[i])

		if err != nil {
			return count, err
		}

		if src != "" {
			existing[src] = true
		}

		count++
	}

	return count, nil
}

// importVideoSrc returns the video src of a lecture's media frame, which for an
// imported lecture uniquely identifies its source YouTube video.
func importVideoSrc(l Lecture) string {
	for _, f := range l.Frames {
		if f.Type == Media {
			return f.MediaFrame.VideoSrc
		}
	}

	return ""
}
