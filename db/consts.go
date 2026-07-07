package db

const BasicRole = "basic"
const ProfessorRole = "professor"
const AdminRole = "administrator"

// Frame types
const QuestionsAndAnswers = "QuestionsAndAnswers"
const Media = "Media"

// Post statuses

const DRAFT = "draft" 
const PUBLISHED = "published"


// Forum sorting options
const NEW = "new" 
const OLD = "old"
const POPULAR = "popular"
const UNDER_THE_RADAR = "under_the_radar"

const THREAD_TYPE_GENERAL = "general"
const THREAD_TYPE_COURSE = "course"

// Google API
const GOOGLE_API = "https://accounts.google.com"


// Transaction Types
const SUBSCRIBER_DEPOSIT = "Subscriber Deposit"
const COURSE_PURCHASE = "Course Purchase"
const LECTURE_PURCHASE = "Lecture Purchase"

// LECTURE_COST is the fixed price, in coins, of an individually purchased
// lecture. Courses carry a per-course cost column; lectures are always 1 coin.
const LECTURE_COST = 1

// Stripe Subscriber Levels
const SILVER = "prod_RLavlU4gWrk7hp"
const GOLD = "prod_RLavwXuZKPyCdz"
const PLATINUM = "prod_RLavhjRQe4mffo"

var Levels = [3]string{ SILVER, GOLD, PLATINUM } 
