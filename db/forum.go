package db

import (
	"database/sql"
)

func GetForumOptions(tx *sql.Tx, ffo ForumFilterOptions) (*ForumOptions, error) {
	ths, err := GetThreadsQuery(tx, ffo)

	if err != nil {
		return nil, err
	}

	lastPage, err := GetLastThreadPageQuery(tx, ffo)

	if err != nil {
		return nil, err
	}

	ffo.LastPage = lastPage
	ffo.PageNums = make([]int, lastPage)

	for i := 0; i < lastPage; i++ {
		ffo.PageNums[i] = i + 1;
	}

	published := true

	cfo := CourseFilterOptions{
		Purchased: nil,
		Published: &published,
		UserId: 0,
	}

	cs, err := GetCoursesQuery(tx, cfo)

	if err != nil {
		return nil, err
	}

	qs, err := GetFramesByType(tx, QuestionsAndAnswers)

	if err != nil {
		return nil, err
	}

	completedQandAFramesForUser, err := CompletedFramesByTypeForUserQuery(tx, QuestionsAndAnswers, ffo.UserId)

	if err != nil {
		return nil, err
	}

	filterFramesByCourse := func(qs *[]Frame, courseId int) (*[]Frame) {	
		if courseId == 0 {
			empty := make([]Frame, 0)
			return &empty 
		}

		filteredQs := make([]Frame, 0)
		for i := 0; i < len(*qs); i++ {
			if (*qs)[i].CourseId == courseId {
				filteredQs = append(filteredQs, (*qs)[i])
			}
		}

		return &filteredQs 
	}
	
	fo := ForumOptions{
		Threads: ths,
		Questions: filterFramesByCourse(qs, ffo.CourseId),
		Courses: cs,
		ForumFilterOptions: ffo,
		NoCompletedQAndAFrames: completedQandAFramesForUser < 1, 
	}

	return &fo, nil
}

func GetThreadOptions(tx *sql.Tx, threadId int, userId int) (*ThreadOptions, error) {
	thread, err := GetThreadQuery(tx, threadId)

	if err != nil {
		return nil, err
	}

	draftUserPost, err := GetPostByThreadUserAndStatusQuery(tx, threadId, userId, DRAFT)

	if err != nil {
		return nil, err
	}

	to := ThreadOptions{
		Thread: thread,
		DraftUserPost: draftUserPost,
	}

	return &to, nil

}

func UpdatePost(tx *sql.Tx, postId int, title string, text string, status string) (Post, error) {
	err := UpdatePostQuery(tx, postId, text, status)

	if err != nil {
		return Post{}, err
	}

	post, err := GetPostByIdQuery(tx, postId)

	if err != nil {
		return Post{}, err
	}

	err = UpdateThreadQuery(tx, post.ThreadId, title)

	if err != nil {
		return Post{}, err
	}

	return post, nil
}

func CreatePost (tx *sql.Tx, text string, threadId int, userId int) (Post, error) {
	postId, err := InsertPostQuery(tx, text, threadId, userId, DRAFT)

	if err != nil {
		return Post{}, err
	}

	post, err := GetPostByIdQuery(tx, postId)

	if err != nil {
		return Post{}, err
	}

	return post, nil
}

func CreateThread (tx *sql.Tx, text string, frameId int, userId int, postStatus string) (Post, error) {
	threadId, err := InsertThreadQuery(tx, frameId) 

	if err != nil {
		return Post{}, err
	}

	postId, err := InsertPostQuery(tx, text, int(threadId), userId, postStatus)

	if err != nil {
		return Post{}, err 
	}

	post, err := GetPostByIdQuery(tx, postId)

	if err != nil {
		return Post{}, err
	}

	return post, nil 
}
