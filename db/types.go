package db

type Thread struct {
	Id            int
	FrameId       int
	Title string
	LectureId int
	Posts         []Post
	FirstPostText string
	QuestionText string
	CourseTitle string
	CourseId int
	ReplyCount int
	CompletedByUser bool
}

type ThreadOptions struct {
	ReturnUrl string
	DraftUserPost Post
	Thread *Thread
}

type Post struct {
	Id       int
	ThreadTitle string
	Text     string
	Status string
	ThreadId int
	User User
}

type Lecture struct {
	Id                  int
	Title               string
	Description         string
	Archived            bool
	Purchased           bool
	FirstLecture        bool
	LastLecture         bool
	LectureOrder        int
	CompletedFrameCount int
	FrameCount          int
	Frames              []Frame
}

type Course struct {
	Id           int
	Title        string
	OwnerId      int
	Author       string
	Description  string
	ThumbnailSrc string
	Lectures     []Lecture
	Cost int
	Purchased bool
	// YoutubePlaylistId is set when the course was imported from a YouTube
	// playlist; empty otherwise.
	YoutubePlaylistId string
}

// ImportedVideo is a playlist video flattened for the db layer (kept free of any
// youtube-package dependency), used when importing or syncing a course playlist.
type ImportedVideo struct {
	VideoId     string
	Title       string
	Description string
	EmbedURL    string
}

// CoursePlaylist links a course to the YouTube playlist it was imported from.
type CoursePlaylist struct {
	CourseId          int
	YoutubePlaylistId string
}

type CoursePageOptions struct {
	Courses   *[]Course
	Lectures  *[]Lecture
	Purchased bool
	// Type is the active tab: "courses" or "lectures".
	Type string
}

type LectureOptions struct {
	Lectures []Lecture
	Lecture  Lecture
}

type CourseFilterOptions struct {
	Published *bool
	Purchased *bool
	UserId int
}

type Frame struct {
	Id                       int
	Title                    string
	Type                     string
	FrameOrder               int
	LectureId                int
	CourseId                 int
	Position                 string
	LastFrame                bool
	UserCompletedFrame       bool
	Archived                 bool
	MediaFrame               MediaFrame
	QuestionsAndAnswersFrame QuestionsAndAnswersFrame
}

type MediaFrame struct {
	Id       int
	Frame    *Frame
	VideoSrc string
}

type QuestionsAndAnswersFrame struct {
	Id    int
	Frame *Frame
}

type User struct {
	Id        int
	Email     string
	FirstName string
	LastName  string
	Password  string
	Role      string
	SubscriptionStripeId string
	Active bool
}

type SubscriptionLevel struct {
	LevelName      string
	StripeId       string
	MonthlyCoinAmt int
}

type ProfileOptions struct {
	User              User
	SubscriptionLevel string
	Tiers             []SubscriptionLevel
}

type UserFrame struct {
	Id               int
	UserId           int
	FrameId          int
	CompletionStatus bool
}

type CourseOptions struct {
	EligibleOwners    []User
	Course            Course
	Courses           []Course
	AvailableLectures []Lecture
}

type FrameOptions struct {
	Frame      Frame
	FrameTypes []string
}

type ForumFilterOptions struct {
	QueryString string;
	QuestionId int;
	CourseId int;
	UserId int;
	SortBy string;
	ThreadType string;
	PerPage int;
	Page int;
	PrevPage int;
	NextPage int;
	LastPage int;
	PageNums []int;
}

type ForumOptions struct {
	Threads *[]Thread;
	Questions *[]Frame;	
	Courses *[]Course;
	ForumFilterOptions ForumFilterOptions;
	NoCompletedQAndAFrames bool;
}

type AnnouncementsOptions struct {
	Announcements []Announcement
	ActiveAnnouncement Announcement
}

type Announcement struct {
	Id int;
	Title string;
	AnnouncementText string;
	StartsAt string;
	EndsAt string;
	NeverExpires bool;
}

type FeaturedLecturer struct {
	Id       int
	ImageSrc string
	Text     string
	Order    int
	// First/Last flag the ends of the ordering so the admin list can hide the
	// up/down reorder arrows where they do not apply.
	First bool
	Last  bool
}

type FeaturedLecturersOptions struct {
	Lecturers      []FeaturedLecturer
	ActiveLecturer FeaturedLecturer
}

type PasswordResetToken struct {
	Id int;
	Email string
	Token string;
	UpdatedAt string;
}
