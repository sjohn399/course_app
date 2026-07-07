package db

import (
	"database/sql"
)

func InsertCoursePlaylistQuery(tx *sql.Tx, courseId int, playlistId string) error {
	query := `
		INSERT INTO course_playlists (course_id, youtube_playlist_id)
		VALUES (?, ?)
		ON CONFLICT(course_id) DO UPDATE SET youtube_playlist_id = excluded.youtube_playlist_id
	`

	_, err := tx.ExecContext(BG_CONTEXT, query, courseId, playlistId)

	return err
}

// GetCoursePlaylistIdQuery returns the YouTube playlist id a course was imported
// from, or an empty string if the course has no associated playlist.
func GetCoursePlaylistIdQuery(tx *sql.Tx, courseId int) (string, error) {
	var playlistId string

	err := tx.QueryRowContext(BG_CONTEXT,
		`SELECT youtube_playlist_id FROM course_playlists WHERE course_id = ?`,
		courseId).Scan(&playlistId)

	if err == sql.ErrNoRows {
		return "", nil
	} else if err != nil {
		return "", err
	}

	return playlistId, nil
}

// PlaylistAlreadyImportedQuery reports whether a course has already been imported
// from the given YouTube playlist.
func PlaylistAlreadyImportedQuery(tx *sql.Tx, playlistId string) (bool, error) {
	var exists bool

	err := tx.QueryRowContext(BG_CONTEXT,
		`SELECT EXISTS(SELECT 1 FROM course_playlists WHERE youtube_playlist_id = ?)`,
		playlistId).Scan(&exists)

	return exists, err
}

// GetCoursePlaylistsQuery returns every course<->playlist link, driving the
// "Sync Now" action that reconciles each course with its playlist.
func GetCoursePlaylistsQuery(tx *sql.Tx) ([]CoursePlaylist, error) {
	query := `SELECT course_id, youtube_playlist_id FROM course_playlists`

	rows, err := tx.QueryContext(BG_CONTEXT, query)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	playlists := make([]CoursePlaylist, 0)

	for rows.Next() {
		cp := CoursePlaylist{}
		err = rows.Scan(&cp.CourseId, &cp.YoutubePlaylistId)

		if err != nil {
			return nil, err
		}

		playlists = append(playlists, cp)
	}

	return playlists, nil
}

func InsertLectureVideoQuery(tx *sql.Tx, lectureId int, videoId string) error {
	query := `
		INSERT INTO lecture_videos (lecture_id, youtube_video_id)
		VALUES (?, ?)
		ON CONFLICT(lecture_id) DO UPDATE SET youtube_video_id = excluded.youtube_video_id
	`

	_, err := tx.ExecContext(BG_CONTEXT, query, lectureId, videoId)

	return err
}

// GetCoursePlaylistLecturesQuery returns the video-id -> lecture-id map for the
// playlist-sourced, still-attached lectures of a course. It is the basis for
// deciding, on sync, which lectures to update, create, or archive.
func GetCoursePlaylistLecturesQuery(tx *sql.Tx, courseId int) (map[string]int, error) {
	query := `
		SELECT lv.youtube_video_id, lv.lecture_id
		FROM lecture_videos lv
		JOIN courses_lectures cl ON cl.lecture_id = lv.lecture_id
		JOIN lectures l ON l.id = lv.lecture_id
		WHERE cl.course_id = ? AND l.archived = FALSE
	`

	rows, err := tx.QueryContext(BG_CONTEXT, query, courseId)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	byVideoId := make(map[string]int)

	for rows.Next() {
		var videoId string
		var lectureId int

		if err := rows.Scan(&videoId, &lectureId); err != nil {
			return nil, err
		}

		byVideoId[videoId] = lectureId
	}

	return byVideoId, nil
}

// newLectureFromVideo builds a lecture carrying a single media frame pointing at
// the video's embeddable player url.
func newLectureFromVideo(v ImportedVideo) Lecture {
	return Lecture{
		Title:       v.Title,
		Description: v.Description,
		Frames: []Frame{
			{
				Title:      v.Title,
				Type:       Media,
				MediaFrame: MediaFrame{VideoSrc: v.EmbedURL},
			},
		},
	}
}

// GetLectureByVideoIdQuery finds any lecture previously imported for the given
// video. The lecture<->video mapping persists whether the lecture is archived,
// detached from its course, or active, so import/sync can re-attach that lecture
// to a course instead of creating a duplicate.
func GetLectureByVideoIdQuery(tx *sql.Tx, videoId string) (int, bool, error) {
	query := `
		SELECT lv.lecture_id
		FROM lecture_videos lv
		JOIN lectures l ON l.id = lv.lecture_id
		WHERE lv.youtube_video_id = ?
		LIMIT 1
	`

	var lectureId int
	err := tx.QueryRowContext(BG_CONTEXT, query, videoId).Scan(&lectureId)

	if err == sql.ErrNoRows {
		return 0, false, nil
	} else if err != nil {
		return 0, false, err
	}

	return lectureId, true, nil
}

func UnarchiveLectureQuery(tx *sql.Tx, lectureId int) error {
	_, err := tx.ExecContext(BG_CONTEXT, `UPDATE lectures SET archived = FALSE WHERE id = ?`, lectureId)

	return err
}

// attachVideoLectureToCourse attaches the lecture for a video to the course. If a
// lecture already exists for that video (archived, detached, or active) it is
// reused: un-archived, refreshed with the current metadata, and re-attached;
// otherwise a new lecture (with a media frame) is created. The lecture<->video
// mapping is recorded either way.
func attachVideoLectureToCourse(tx *sql.Tx, courseId int, v ImportedVideo) error {
	lectureId, exists, err := GetLectureByVideoIdQuery(tx, v.VideoId)

	if err != nil {
		return err
	}

	if exists {
		// Ensure the existing lecture is active (no-op if it already is) and
		// up to date, then (re-)attach it to the course.
		if err := UnarchiveLectureQuery(tx, lectureId); err != nil {
			return err
		}

		if _, err := UpdateLectureQuery(tx, Lecture{Id: lectureId, Title: v.Title, Description: v.Description}); err != nil {
			return err
		}

		// The lecture<->video mapping already exists (it is how we found the
		// lecture), so only the course attachment needs restoring.
		return InsertCourseLectureQuery(tx, courseId, lectureId)
	}

	lecture, err := CreateLecture(tx, newLectureFromVideo(v))

	if err != nil {
		return err
	}

	if err := InsertLectureVideoQuery(tx, lecture.Id, v.VideoId); err != nil {
		return err
	}

	return InsertCourseLectureQuery(tx, courseId, lecture.Id)
}

// ImportCourseFromPlaylist creates a course from playlist videos: one lecture
// (with a media frame) per video, attached in playlist order, plus the
// course<->playlist and lecture<->video links that let the course be synced.
func ImportCourseFromPlaylist(tx *sql.Tx, course Course, playlistId string, videos []ImportedVideo) (int64, error) {
	courseId, err := InsertCourseQuery(tx, course)

	if err != nil {
		return 0, err
	}

	err = InsertCoursePlaylistQuery(tx, int(courseId), playlistId)

	if err != nil {
		return 0, err
	}

	for _, v := range videos {
		if err := attachVideoLectureToCourse(tx, int(courseId), v); err != nil {
			return 0, err
		}
	}

	return courseId, nil
}

// SyncCoursePlaylist reconciles a course's playlist-sourced lectures with the
// current playlist videos: it updates the title/description of surviving
// lectures, creates lectures (with media frames) for new videos appended at the
// end, and removes (detaches) from the course any lectures whose videos were
// removed from the playlist. Detached lectures are left intact (not archived) so
// they remain reusable.
func SyncCoursePlaylist(tx *sql.Tx, courseId int, videos []ImportedVideo) error {
	existing, err := GetCoursePlaylistLecturesQuery(tx, courseId)

	if err != nil {
		return err
	}

	current := make(map[string]bool, len(videos))
	for _, v := range videos {
		current[v.VideoId] = true
	}

	// Detach lectures whose videos are no longer in the playlist. The lectures
	// (and their video mapping) are left intact — not archived — so if the video
	// returns, the same lecture is re-attached rather than duplicated.
	for videoId, lectureId := range existing {
		if current[videoId] {
			continue
		}

		if err := RemoveCourseLectureQuery(tx, courseId, lectureId); err != nil {
			return err
		}
	}

	// Update surviving lectures; attach (restoring an archived lecture if one
	// exists) for videos not already in the course.
	for _, v := range videos {
		if lectureId, ok := existing[v.VideoId]; ok {
			_, err := UpdateLectureQuery(tx, Lecture{Id: lectureId, Title: v.Title, Description: v.Description})

			if err != nil {
				return err
			}

			continue
		}

		if err := attachVideoLectureToCourse(tx, courseId, v); err != nil {
			return err
		}
	}

	return nil
}
