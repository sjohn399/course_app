/*
 * Migration: Step -> Lecture, decoupled from Course (many-to-many).
 *
 * Converts a production database (lecture data living in the `steps` table) to
 * the new model:
 *   - Promotes `steps` to the canonical `lectures` table and drops its
 *     course_id / step_order columns.
 *   - Introduces the `courses_lectures` join table (a lecture can be packaged
 *     into many courses, with per-course ordering), backfilled from the old
 *     step columns.
 *   - Renames frames.step_id to frames.lecture_id and retargets its foreign key
 *     at lectures (rebuilding the table, since SQLite does not rewrite foreign
 *     key references on a table rename).
 *   - Drops abandoned lecture scaffolding tables from an earlier experiment.
 *
 * Run against an existing database, e.g.:
 *   sqlite3 tu.db < sqlite/migrations/lectures.sql
 */

PRAGMA foreign_keys = OFF;

BEGIN TRANSACTION;

/* 0. Remove abandoned, near-empty lecture scaffolding from a prior attempt so
 *    the names below are free to use. These never held real data. */
DROP TABLE IF EXISTS lecture_media_frames;
DROP TABLE IF EXISTS lecture_frames;
DROP TABLE IF EXISTS courses_lectures;
DROP TABLE IF EXISTS lectures;

/* 1. Promote steps to lectures. Foreign keys that referenced steps (notably
 *    frames.lecture_id) are retargeted to lectures by the rename. */
ALTER TABLE steps RENAME TO lectures;

/* 2. Create the many-to-many join table. */
CREATE TABLE courses_lectures (
  id INTEGER PRIMARY KEY,
	course_id INTEGER NOT NULL,
	lecture_id INTEGER NOT NULL,
	lecture_order INTEGER NOT NULL,

	CONSTRAINT unique_course_lecture UNIQUE(course_id, lecture_id)

	FOREIGN KEY (course_id)
		REFERENCES courses (id)
			ON DELETE CASCADE
			ON UPDATE NO ACTION,

	FOREIGN KEY (lecture_id)
		REFERENCES lectures (id)
			ON DELETE CASCADE
			ON UPDATE NO ACTION
);

/* 3. Backfill the join from each lecture's old course_id / step_order. */
INSERT INTO courses_lectures (course_id, lecture_id, lecture_order)
SELECT course_id, id, step_order FROM lectures;

/* 4. Rebuild lectures without the now-redundant course_id / step_order columns
 *    (course_id carries a foreign key, so a plain DROP COLUMN is not allowed). */
CREATE TABLE lectures_new (
  id INTEGER PRIMARY KEY,
	title TEXT NOT NULL,
	description TEXT NOT NULL,
	archived INTEGER DEFAULT FALSE
);

INSERT INTO lectures_new (id, title, description, archived)
SELECT id, title, description, archived FROM lectures;

DROP TABLE lectures;
ALTER TABLE lectures_new RENAME TO lectures;

/* 5. Point frames at lectures: rename step_id -> lecture_id and retarget the
 *    foreign key. The frame ids are preserved, so rows in media_frames,
 *    q_and_a_frames, users_frames and threads keep referencing the right frame. */
CREATE TABLE frames_new (
  id INTEGER PRIMARY KEY,
	title TEXT NOT NULL,
	type TEXT NOT NULL,
	frame_order INTEGER NOT NULL,
	archived INTEGER DEFAULT FALSE,
	lecture_id INTEGER NOT NULL,

	CHECK (LENGTH(type) > 0),

	FOREIGN KEY (lecture_id)
		REFERENCES lectures (id)
			ON DELETE CASCADE
			ON UPDATE NO ACTION
);

INSERT INTO frames_new (id, title, type, frame_order, archived, lecture_id)
SELECT id, title, type, frame_order, archived, step_id FROM frames;

DROP TABLE frames;
ALTER TABLE frames_new RENAME TO frames;

CREATE INDEX IF NOT EXISTS idx_courses_lectures_course_id ON courses_lectures(course_id);
CREATE INDEX IF NOT EXISTS idx_courses_lectures_lecture_id ON courses_lectures(lecture_id);

COMMIT;

PRAGMA foreign_keys = ON;
