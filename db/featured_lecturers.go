package db

import (
	"database/sql"
	"errors"
)

// GetFeaturedLecturersQuery returns every featured lecturer in display order and
// flags the first/last so the admin list can hide the reorder arrows at the ends.
func GetFeaturedLecturersQuery(tx *sql.Tx) ([]FeaturedLecturer, error) {
	query := `
		SELECT id, image_src, lecturer_text, lecturer_order
		FROM featured_lecturers
		ORDER BY lecturer_order
	`

	rows, err := tx.QueryContext(BG_CONTEXT, query)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	lecturers := make([]FeaturedLecturer, 0)

	for rows.Next() {
		l := FeaturedLecturer{}
		err = rows.Scan(&l.Id, &l.ImageSrc, &l.Text, &l.Order)

		if err != nil {
			return nil, err
		}

		lecturers = append(lecturers, l)
	}

	if len(lecturers) > 0 {
		lecturers[0].First = true
		lecturers[len(lecturers)-1].Last = true
	}

	return lecturers, nil
}

// GetFeaturedLecturersOptions backs the admin page: the list plus an empty active
// lecturer for the create form.
func GetFeaturedLecturersOptions(tx *sql.Tx) (FeaturedLecturersOptions, error) {
	lecturers, err := GetFeaturedLecturersQuery(tx)

	if err != nil {
		return FeaturedLecturersOptions{}, err
	}

	return FeaturedLecturersOptions{Lecturers: lecturers, ActiveLecturer: FeaturedLecturer{}}, nil
}

func GetFeaturedLecturerQuery(tx *sql.Tx, id int) (FeaturedLecturer, error) {
	query := `SELECT id, image_src, lecturer_text, lecturer_order FROM featured_lecturers WHERE id = ?`

	l := FeaturedLecturer{}
	err := tx.QueryRowContext(BG_CONTEXT, query, id).Scan(&l.Id, &l.ImageSrc, &l.Text, &l.Order)

	if err != nil {
		return FeaturedLecturer{}, err
	}

	return l, nil
}

// InsertFeaturedLecturerQuery appends a lecturer after any existing ones.
func InsertFeaturedLecturerQuery(tx *sql.Tx, imageSrc string, text string) error {
	query := `
		INSERT INTO featured_lecturers (image_src, lecturer_text, lecturer_order)
		VALUES (?, ?, (SELECT IFNULL(MAX(lecturer_order), 0) + 1 FROM featured_lecturers))
	`

	_, err := tx.ExecContext(BG_CONTEXT, query, imageSrc, text)

	return err
}

func UpdateFeaturedLecturerQuery(tx *sql.Tx, id int, imageSrc string, text string) error {
	query := `UPDATE featured_lecturers SET image_src = ?, lecturer_text = ? WHERE id = ?`

	_, err := tx.ExecContext(BG_CONTEXT, query, imageSrc, text, id)

	return err
}

func DeleteFeaturedLecturerQuery(tx *sql.Tx, id int) error {
	query := `DELETE FROM featured_lecturers WHERE id = ?`

	_, err := tx.ExecContext(BG_CONTEXT, query, id)

	return err
}

// MoveFeaturedLecturerQuery swaps a lecturer's position with its neighbour in the
// given direction ("up" toward the front, "down" toward the back) by exchanging
// their lecturer_order values. Neighbours are found by order adjacency, so it is
// safe even if the ordering has gaps, and moving past a boundary is a no-op.
func MoveFeaturedLecturerQuery(tx *sql.Tx, id int, direction string) error {
	var neighbourQuery string

	switch direction {
	case "up":
		neighbourQuery = `
			SELECT id, lecturer_order FROM featured_lecturers
			WHERE lecturer_order < ?
			ORDER BY lecturer_order DESC
			LIMIT 1
		`
	case "down":
		neighbourQuery = `
			SELECT id, lecturer_order FROM featured_lecturers
			WHERE lecturer_order > ?
			ORDER BY lecturer_order ASC
			LIMIT 1
		`
	default:
		return errors.New("direction must be 'up' or 'down'")
	}

	var currentOrder int
	err := tx.QueryRowContext(BG_CONTEXT,
		`SELECT lecturer_order FROM featured_lecturers WHERE id = ?`, id).Scan(&currentOrder)

	if err != nil {
		return err
	}

	var neighbourId, neighbourOrder int
	err = tx.QueryRowContext(BG_CONTEXT, neighbourQuery, currentOrder).Scan(&neighbourId, &neighbourOrder)

	if err == sql.ErrNoRows {
		// Already at the boundary; nothing to swap.
		return nil
	} else if err != nil {
		return err
	}

	update := `UPDATE featured_lecturers SET lecturer_order = ? WHERE id = ?`

	_, err = tx.ExecContext(BG_CONTEXT, update, neighbourOrder, id)

	if err != nil {
		return err
	}

	_, err = tx.ExecContext(BG_CONTEXT, update, currentOrder, neighbourId)

	return err
}
