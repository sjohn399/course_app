package db

import (
	"database/sql"
	"time"
)

func CreateAnnouncement(tx *sql.Tx, 
		title string,
		announcementText string,
		startsAt time.Time,
		endsAt time.Time,
		neverExpires bool,
) error {
	announcementId, err := InsertAnnouncementQuery(tx, title, announcementText, startsAt, endsAt, neverExpires)

	if err != nil {
		return err
	}

	userIds, err := GetAllUserIdsQuery(tx)

	if err != nil {
		return err
	}

	for i := 0; i < len(*userIds); i++ {
		err := InsertUsersAnnouncementsQuery(tx, (*userIds)[i], announcementId)

		if err != nil {
			return err
		}
	}

	return nil
}

func RotateToNextAnnouncement(tx *sql.Tx, userId int, announcementId int) (Announcement, error) {
	err := DeleteUserAnnouncementQuery(tx, userId, announcementId)

	if err != nil {
		return Announcement{}, err
	}

	ann, err := GetNextAnnouncementForUserQuery(tx, userId)

	if err != nil {
		return Announcement{}, err
	}

	return ann, nil
}

func GetAnnouncementsOptions(tx *sql.Tx) (AnnouncementsOptions, error) {	
	ad := AnnouncementsOptions{}

	announcements, err := GetAnnouncementsQuery(tx)

	if err != nil {
		return AnnouncementsOptions{}, err
	}

	ad.Announcements = announcements
	ad.ActiveAnnouncement = Announcement{}

	return ad, nil
}
