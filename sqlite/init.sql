PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS subscription_levels (
	id INTEGER PRIMARY KEY,
	level_name TEXT NOT NULL,
	monthly_coin_amt INTEGER DEFAULT 0,
	stripe_id TEXT,
	created_at DATETIME DEFAULT (datetime('now')),
  updated_at DATETIME DEFAULT (datetime('now'))
);

CREATE TRIGGER set_subscription_levels_updated_at_timestamp
AFTER UPDATE ON subscription_levels 
FOR EACH ROW
BEGIN
    UPDATE subscription_levels 
    SET updated_at = datetime('now')
    WHERE id = OLD.id;
END;

CREATE TABLE IF NOT EXISTS roles (
  id INTEGER PRIMARY KEY,
	name TEXT NOT NULL
); 

CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY,
	first_name TEXT,
	last_name TEXT,
	email TEXT UNIQUE NOT NULL,
	password BLOB,
	role_id INTEGER NOT NULL,
	subscription_level_id INTEGER NOT NULL,
	active INTEGER NOT NULL DEFAULT FALSE,

	FOREIGN KEY (subscription_level_id)
		REFERENCES subscription_levels (id)
		ON DELETE CASCADE
		ON UPDATE NO ACTION,

	FOREIGN KEY (role_id)
		REFERENCES roles (id)
		ON DELETE CASCADE
		ON UPDATE NO ACTION 	
); 

CREATE TABLE IF NOT EXISTS accounts (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL,
	balance INTEGER DEFAULT 0,

	FOREIGN KEY (user_id)
		REFERENCES users (id)
		ON DELETE CASCADE 
		ON UPDATE NO ACTION 	
);

CREATE TABLE IF NOT EXISTS transaction_types (
	id INTEGER PRIMARY KEY,
	transaction_type_name TEXT NOT NULL,
	created_at DATETIME DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS account_transactions (
	id INTEGER PRIMARY KEY,
	account_id INTEGER NOT NULL,
	amount_changed INTEGER DEFAULT 0,
	transaction_type_id INTEGER NOT NULL,
	created_at DATETIME DEFAULT (datetime('now')),
  updated_at DATETIME DEFAULT (datetime('now')),

	FOREIGN KEY (account_id)
		REFERENCES accounts (id)
		ON DELETE CASCADE 
		ON UPDATE NO ACTION 	
	FOREIGN KEY (transaction_type_id)
		REFERENCES transaction_types (id)
		ON DELETE SET NULL 
		ON UPDATE NO ACTION 	
);

CREATE TRIGGER set_account_transactions_updated_at_timestamp
AFTER UPDATE ON account_transactions 
FOR EACH ROW
BEGIN
    UPDATE account_transactions 
    SET updated_at = datetime('now')
    WHERE id = OLD.id;
END;

CREATE TABLE IF NOT EXISTS announcements (
  id INTEGER PRIMARY KEY,
	title TEXT NOT NULL,
	announcement_text TEXT NOT NULL,
  starts_at DATETIME NOT NULL,
	ends_at DATETIME NOT NULL,
	never_expires INTEGER NOT NULL DEFAULT FALSE
); 

CREATE INDEX idx_announcements_starts_at ON announcements(starts_at);
CREATE INDEX idx_announcements_ends_at ON announcements(ends_at);
CREATE INDEX idx_announcements_never_expires ON announcements(never_expires);

CREATE TABLE IF NOT EXISTS featured_lecturers (
  id INTEGER PRIMARY KEY,
	image_src TEXT NOT NULL,
	lecturer_text TEXT NOT NULL,
	lecturer_order INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS users_announcements (
  id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL,
	announcement_id INTEGER NOT NULL,

	FOREIGN KEY (user_id)
		REFERENCES users (id) 
			ON DELETE CASCADE 
			ON UPDATE NO ACTION,

	FOREIGN KEY (announcement_id)
		REFERENCES announcements (id) 
			ON DELETE CASCADE 
			ON UPDATE NO ACTION
); 

CREATE INDEX idx_users_announcements_user_id ON users_announcements(user_id);

CREATE TABLE IF NOT EXISTS users_courses (
  id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL,
	course_id INTEGER NOT NULL,
	enrolled INTEGER DEFAULT FALSE,

	CONSTRAINT unique_course_and_user UNIQUE(user_id, course_id)

	FOREIGN KEY (user_id)
		REFERENCES users (id) 
			ON DELETE CASCADE 
			ON UPDATE NO ACTION,

	FOREIGN KEY (course_id)
		REFERENCES courses (id) 
			ON DELETE CASCADE 
			ON UPDATE NO ACTION
); 

CREATE INDEX idx_users_courses_user_id ON users_courses(user_id);

CREATE TABLE IF NOT EXISTS courses (
  id INTEGER PRIMARY KEY,
	owner_id INTEGER NOT NULL,
	title TEXT NOT NULL,
	author TEXT NOT NULL,
	description TEXT NOT NULL,
	published INTEGER DEFAULT FALSE,
	cost INTEGER DEFAULT 0,
	thumbnail_src TEXT NOT NULL,

	FOREIGN KEY (owner_id)
		REFERENCES users (id) 
			ON DELETE SET NULL
			ON UPDATE NO ACTION
); 

CREATE TABLE IF NOT EXISTS lectures (
  id INTEGER PRIMARY KEY,
	title TEXT NOT NULL,
	description TEXT NOT NULL,
	archived INTEGER DEFAULT FALSE
);

CREATE TABLE IF NOT EXISTS courses_lectures (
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

CREATE INDEX idx_courses_lectures_course_id ON courses_lectures(course_id);
CREATE INDEX idx_courses_lectures_lecture_id ON courses_lectures(lecture_id);

CREATE TABLE IF NOT EXISTS users_lectures (
  id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL,
	lecture_id INTEGER NOT NULL,

	CONSTRAINT unique_lecture_and_user UNIQUE(user_id, lecture_id)

	FOREIGN KEY (user_id)
		REFERENCES users (id)
			ON DELETE CASCADE
			ON UPDATE NO ACTION,

	FOREIGN KEY (lecture_id)
		REFERENCES lectures (id)
			ON DELETE CASCADE
			ON UPDATE NO ACTION
);

CREATE INDEX idx_users_lectures_user_id ON users_lectures(user_id);

CREATE TABLE IF NOT EXISTS course_playlists (
  id INTEGER PRIMARY KEY,
	course_id INTEGER NOT NULL,
	youtube_playlist_id TEXT NOT NULL,

	CONSTRAINT unique_course_playlist UNIQUE(course_id)

	FOREIGN KEY (course_id)
		REFERENCES courses (id)
			ON DELETE CASCADE
			ON UPDATE NO ACTION
);

CREATE TABLE IF NOT EXISTS lecture_videos (
  id INTEGER PRIMARY KEY,
	lecture_id INTEGER NOT NULL,
	youtube_video_id TEXT NOT NULL,

	CONSTRAINT unique_lecture_video UNIQUE(lecture_id)

	FOREIGN KEY (lecture_id)
		REFERENCES lectures (id)
			ON DELETE CASCADE
			ON UPDATE NO ACTION
);

CREATE TABLE IF NOT EXISTS frames (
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

CREATE TABLE IF NOT EXISTS users_frames (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL,
	frame_id INTEGER NOT NULL,
	completion_status INTEGER DEFAULT FALSE,

	FOREIGN KEY (user_id)
		REFERENCES users (id)
			ON DELETE CASCADE
			ON UPDATE NO ACTION,

	FOREIGN KEY (frame_id)
		REFERENCES frames (id)
			ON DELETE CASCADE
			ON UPDATE NO ACTION
);

CREATE INDEX idx_users_frames_user_id_status ON users_frames(user_id, completion_status);

CREATE TABLE IF NOT EXISTS media_frames (
	id INTEGER PRIMARY KEY,
	video_src TEXT NOT NULL,
	frame_id INTEGER NOT NULL,
	FOREIGN KEY (frame_id)
	 REFERENCES frames (id)
	  ON DELETE CASCADE
	  ON UPDATE NO ACTION
);

CREATE TABLE IF NOT EXISTS q_and_a_frames (
	id INTEGER PRIMARY KEY,
	frame_id INTEGER NOT NULL,
	FOREIGN KEY (frame_id)
	 REFERENCES frames (id)
	  ON DELETE CASCADE
	  ON UPDATE NO ACTION
);

CREATE TABLE IF NOT EXISTS threads (
	id INTEGER PRIMARY KEY,
	title TEXT,
	frame_id INTEGER DEFAULT 0,
	created_at DATETIME DEFAULT (datetime('now')),
  updated_at DATETIME DEFAULT (datetime('now'))
);

CREATE INDEX idx_threads_created_at ON threads(created_at);

CREATE TRIGGER set_threads_updated_at_timestamp
AFTER UPDATE ON threads 
FOR EACH ROW
BEGIN
    UPDATE threads 
    SET updated_at = datetime('now')
    WHERE id = OLD.id;
END;

CREATE TABLE IF NOT EXISTS posts (
	id INTEGER PRIMARY KEY,
	text TEXT NOT NULL,
	status TEXT,
	thread_id INTEGER NOT NULL,
	user_id INTEGER NOT NULL,
	created_at DATETIME DEFAULT (datetime('now')),
  updated_at DATETIME DEFAULT (datetime('now')),
	FOREIGN KEY (thread_id)
	 REFERENCES threads (id)
	  ON UPDATE NO ACTION
	FOREIGN KEY (user_id)
	 REFERENCES users (id)
	  ON UPDATE NO ACTION
);

CREATE INDEX idx_posts_thread_id ON posts(thread_id);

CREATE TRIGGER set_posts_updated_at_timestamp
AFTER UPDATE ON posts 
FOR EACH ROW
BEGIN
    UPDATE posts 
    SET updated_at = datetime('now')
    WHERE id = OLD.id;
END;

CREATE TABLE IF NOT EXISTS password_reset_tokens (
	id INTEGER PRIMARY KEY,
	token TEXT NOT NULL,	
	user_id INTEGER,
	created_at DATETIME DEFAULT (datetime('now')),
  updated_at DATETIME DEFAULT (datetime('now')),

	FOREIGN KEY (user_id)
	 REFERENCES users (id)
	  ON UPDATE NO ACTION
);

CREATE TRIGGER set_password_reset_tokens_updated_at_timestamp
AFTER UPDATE ON password_reset_tokens 
FOR EACH ROW
BEGIN
    UPDATE password_reset_tokens 
    SET updated_at = datetime('now')
    WHERE id = OLD.id;
END;


/* Standard Roles */
INSERT INTO roles (name) VALUES ("basic");
INSERT INTO roles (name) VALUES ("professor");
INSERT INTO roles (name) VALUES ("administrator");

INSERT INTO subscription_levels (level_name, stripe_id, monthly_coin_amt) VALUES ("unsubscribed", "", 0);
INSERT INTO subscription_levels (level_name, stripe_id, monthly_coin_amt) VALUES ("silver", "prod_RLavlU4gWrk7hp", 1);
INSERT INTO subscription_levels (level_name, stripe_id, monthly_coin_amt) VALUES ("gold", "prod_RLavwXuZKPyCdz", 2);
INSERT INTO subscription_levels (level_name, stripe_id, monthly_coin_amt) VALUES ("platinum", "prod_RLavhjRQe4mffo", 3);

INSERT INTO transaction_types (transaction_type_name) VALUES ("Subscriber Deposit");
INSERT INTO transaction_types (transaction_type_name) VALUES ("Course Purchase");
INSERT INTO transaction_types (transaction_type_name) VALUES ("Lecture Purchase");
