PRAGMA foreign_keys = ON;

BEGIN;

/* Add new tables */
CREATE TABLE IF NOT EXISTS transaction_types (
	id INTEGER PRIMARY KEY,
	transaction_type_name TEXT NOT NULL,
	created_at DATETIME DEFAULT (datetime('now'))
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

INSERT INTO transaction_types (transaction_type_name) VALUES ("Subscriber Deposit");
INSERT INTO transaction_types (transaction_type_name) VALUES ("Course Purchase");

CREATE TRIGGER set_account_transactions_updated_at_timestamp
AFTER UPDATE ON account_transactions 
FOR EACH ROW
BEGIN
    UPDATE account_transactions 
    SET updated_at = datetime('now')
    WHERE id = OLD.id;
END;

/* Add unique constraint */
CREATE TABLE IF NOT EXISTS users_courses_tmp (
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

INSERT INTO users_courses_tmp SELECT * from users_courses;

DROP TABLE users_courses;

ALTER TABLE users_courses_tmp RENAME TO users_courses;

/* Add cost */
ALTER TABLE courses ADD COLUMN cost INTEGER DEFAULT 0;
UPDATE courses SET cost = 1;

ALTER TABLE subscription_levels ADD COLUMN monthly_coin_amt INTEGER DEFAULT 0;

UPDATE subscription_levels SET monthly_coin_amt = 0 WHERE level_name = "unsubscribed";
UPDATE subscription_levels SET monthly_coin_amt = 1 WHERE level_name = "silver";
UPDATE subscription_levels SET monthly_coin_amt = 2 WHERE level_name = "gold";
UPDATE subscription_levels SET monthly_coin_amt = 3 WHERE level_name = "platinum";

INSERT INTO accounts (user_id, balance) SELECT id, 0 FROM users;

COMMIT;
