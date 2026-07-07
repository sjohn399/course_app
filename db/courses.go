package db

import (
	"database/sql"
)

func GetCourseOptions(tx *sql.Tx, userId int, userRole string, courseId int) (*CourseOptions, error) {
	eligibleOwners, err := GetEligibleOwnersQuery(tx, userId, userRole)

	if err != nil {
		return nil, err
	}

	course, err := GetCourseQuery(tx, courseId, userId)

	if err != nil {
		return nil, err
	}

	course.YoutubePlaylistId, err = GetCoursePlaylistIdQuery(tx, courseId)

	if err != nil {
		return nil, err
	}

	cfo := CourseFilterOptions{
		Published: nil,
		Purchased: nil,
		UserId: userId,
	}

	courses, err := GetCoursesQuery(tx, cfo)

	if err != nil {
		return nil, err
	}

	allLectures, err := GetLecturesQuery(tx)

	if err != nil {
		return nil, err
	}

	// Lectures available to attach are all lectures not already packaged into
	// this course.
	attached := make(map[int]bool)
	for _, l := range course.Lectures {
		attached[l.Id] = true
	}

	available := make([]Lecture, 0)
	for _, l := range *allLectures {
		if !attached[l.Id] {
			available = append(available, l)
		}
	}

	co := CourseOptions{}
	co.EligibleOwners = *eligibleOwners
	co.Course = course
	co.Courses = *courses
	co.AvailableLectures = available

	return &co, nil
}

func CreateCourse(tx *sql.Tx, c Course) (int64, error) {
	courseId, err := InsertCourseQuery(tx, c)

	if err != nil {
		return 0, err
	}

	// Lectures are authored independently; packaging a course just attaches the
	// already-created lectures (by id) in order.
	for i := 0; i < len(c.Lectures); i++ {
		err = InsertCourseLectureQuery(tx, int(courseId), c.Lectures[i].Id)

		if err != nil {
			return 0, err
		}
	}

	return courseId, nil
}

func UpdateCourse(tx *sql.Tx, c Course) error {
	var err error

	if c.Cost == 0 {
		userIds, err := GetAllUserIdsQuery(tx)

		for _, id := range (*userIds) {
			err = EnrollInCourseQuery(tx, c.Id, id)

			if err != nil {
				return err
			}
		}
	}

	err = UpdateCourseQuery(tx, c)

	if err != nil {
		return err
	}

	return nil
}
