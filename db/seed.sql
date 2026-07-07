/* Political Philosophy 101 */
INSERT INTO courses (title, author, description, thumbnail_src) VALUES ("Political Philosophy 101", "Benjamin Studebaker", "Some description", "/images/pol_phil_101.png");

/* Lectures are authored independently of any course. */

/* Plato */
INSERT INTO lectures (title, description) VALUES ("Plato", "Explore the ancient world.");

INSERT INTO frames (title, type, lecture_id, frame_order) VALUES ("Introduction To Plato", "Media", (SELECT id FROM lectures WHERE title = "Plato"), 1);
INSERT INTO media_frames (video_src, frame_id) VALUES ("https://www.youtube.com/embed/L7X1T9Un6tM?si=uBEGDZwnxsUGqlqf", (SELECT id FROM frames WHERE title = "Introduction To Plato"));

INSERT INTO frames (title, type, lecture_id, frame_order) VALUES ("What's the deal with Plato?", "QuestionsAndAnswers", (SELECT id FROM lectures WHERE title = "Plato"), 2);
INSERT INTO q_and_a_frames (frame_id) VALUES ((SELECT id FROM frames WHERE title = "What's the deal with Plato?"));

INSERT INTO threads (frame_id) VALUES ((SELECT id FROM frames WHERE title = "What's the deal with Plato?"));
INSERT INTO posts (text, thread_id) VALUES ("This is a post of some one sort!!!!!", (SELECT id FROM threads ORDER BY id DESC LIMIT 1));
INSERT INTO posts (text, thread_id) VALUES ("This is a post of some two sort!!!!!", (SELECT id FROM threads ORDER BY id DESC LIMIT 1));
INSERT INTO posts (text, thread_id) VALUES ("This is a post of some three sort!!!!!", (SELECT id FROM threads ORDER BY id DESC LIMIT 1));
INSERT INTO posts (text, thread_id) VALUES ("This is a post of some four sort!!!!!", (SELECT id FROM threads ORDER BY id DESC LIMIT 1));
INSERT INTO posts (text, thread_id) VALUES ("This is a post of some five sort!!!!!", (SELECT id FROM threads ORDER BY id DESC LIMIT 1));

/* Aristotle */
INSERT INTO lectures (title, description) VALUES ("Aristotle", "Explore Aristotle.");

INSERT INTO frames (title, type, lecture_id, frame_order) VALUES ("Introduction To Aristotle", "Media", (SELECT id FROM lectures WHERE title = "Aristotle"), 1);
INSERT INTO media_frames (video_src, frame_id) VALUES ("https://www.youtube.com/embed/wAicUD7yxUk?si=JyZ5rfQ0T9NJRSgg", (SELECT id FROM frames WHERE title = "Introduction To Aristotle"));

INSERT INTO frames (title, type, lecture_id, frame_order) VALUES ("What's the deal with Aristotle?", "QuestionsAndAnswers", (SELECT id FROM lectures WHERE title = "Aristotle"), 2);
INSERT INTO q_and_a_frames (frame_id) VALUES ((SELECT id FROM frames WHERE title = "What's the deal with Aristotle?"));

/* Aquinas */
INSERT INTO lectures (title, description) VALUES ("Aquinas", "Explore Aquinas.");

INSERT INTO frames (title, type, lecture_id, frame_order) VALUES ("Introduction To Aquinas", "Media", (SELECT id FROM lectures WHERE title = "Aquinas"), 1);
INSERT INTO media_frames (video_src, frame_id) VALUES ("https://www.youtube.com/embed/v2whXHW4YH8?si=VMR3J6Vhp79ChMOZ", (SELECT id FROM frames WHERE title = "Introduction To Aquinas"));

INSERT INTO frames (title, type, lecture_id, frame_order) VALUES ("What's the deal with Aquinas?", "QuestionsAndAnswers", (SELECT id FROM lectures WHERE title = "Aquinas"), 2);
INSERT INTO q_and_a_frames (frame_id) VALUES ((SELECT id FROM frames WHERE title = "What's the deal with Aquinas?"));

/* Package the lectures into the course in order. */
INSERT INTO courses_lectures (course_id, lecture_id, lecture_order) VALUES ((SELECT id FROM courses WHERE title = "Political Philosophy 101"), (SELECT id FROM lectures WHERE title = "Plato"), 1);
INSERT INTO courses_lectures (course_id, lecture_id, lecture_order) VALUES ((SELECT id FROM courses WHERE title = "Political Philosophy 101"), (SELECT id FROM lectures WHERE title = "Aristotle"), 2);
INSERT INTO courses_lectures (course_id, lecture_id, lecture_order) VALUES ((SELECT id FROM courses WHERE title = "Political Philosophy 101"), (SELECT id FROM lectures WHERE title = "Aquinas"), 3);
