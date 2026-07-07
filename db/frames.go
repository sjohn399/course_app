package db

import (
	"database/sql"
	"errors"
	"fmt"
)

func UpdateFrame(tx *sql.Tx, frameId int, updateF Frame) error {
	if frameId == 0 {
		return errors.New("frameId is required but not present.")
	}

	f, err := GetFrameByIdQuery(tx, frameId)

	if err != nil {
		return err
	}

	if f.Id == 0 {
		return errors.New("Unable to find frame to update")
	}

	if f.Type != updateF.Type {
		errStr := fmt.Sprintf("Mismatch of existing frame type %v and update frame type %v", f.Type, updateF.Type)
		return errors.New(errStr)
	}

	err = UpdateFrameQuery(tx, f.Id, updateF)

	if err != nil {
		return err
	}

	switch f.Type {
	case QuestionsAndAnswers:
		// No-op for now
	case Media:
		err = UpdateMediaFrameQuery(tx, f.Id, updateF.MediaFrame)
	default:
		err = errors.New(fmt.Sprintf("Unknown frame type: %d\n", f.Type))
	}

	if err != nil {
		return err
	}

	return nil
}

func CreateFrame(tx *sql.Tx, f Frame) (Frame, error) {
	f, err := InsertFrameQuery(tx, f)

	if err != nil {
		return Frame{}, err
	}

	err = InsertUsersFramesForFrameQuery(tx, f)

	if err != nil {
		return Frame{}, err
	}

	switch f.Type {
	case Media:
		f.MediaFrame, err = InsertMediaFrameQuery(tx, f.MediaFrame, f.Id)
	case QuestionsAndAnswers:
		f.QuestionsAndAnswersFrame, err = InsertQuestionsAndAnswersFrameQuery(tx, f.QuestionsAndAnswersFrame, f.Id)
	default:
		return Frame{}, errors.New("Unknown frame type.")
	}

	if err != nil {
		return Frame{}, err
	}

	return f, err
}

func DeleteFrame(tx *sql.Tx, frameId int) error {
	if frameId == 0 {
		return errors.New("frameId required but not present")
	}

	f, err := GetFrameByIdQuery(tx, frameId)

	if err != nil {
		return err
	}

	if f.Id == 0 {
		err = errors.New("Frame does not exist.")
		return err
	}

	err = DeleteFrameQuery(tx, f.Id)

	if err != nil {
		return err
	}

	err = ResetFrameOrderForLectureQuery(tx, f.LectureId)

	if err != nil {
		return err
	}

	return nil
}

func GetNextFrame(tx *sql.Tx, frameId int, lectureId int, dir int, userId int) (Frame, error) {
	f, err := GetFrameByIdQuery(tx, frameId)

	if err != nil {
		return Frame{}, err
	}

	var nextFrameOrder int

	if dir == 1 {
		err = UpdateUserFrameQuery(tx, frameId, userId, true)

		if err != nil {
			return Frame{}, err
		}

		nextFrameOrder = f.FrameOrder + 1
	} else {
		nextFrameOrder = f.FrameOrder - 1
	}

	if f.Id == 0 {
		f.LectureId = lectureId
	}

	f, err = GetFrameByLectureIdAndFrameOrderQuery(tx, f.LectureId, nextFrameOrder, userId)

	if err == sql.ErrNoRows {
		return Frame{}, nil
	} else if err != nil {
		return Frame{}, err
	}

	if err != nil {
		return Frame{}, err
	}

	return f, nil
}

func GetFrameOptions(tx *sql.Tx, frameId int) (FrameOptions, error) {
	fo := FrameOptions{}

	fo.FrameTypes = []string{QuestionsAndAnswers, Media}

	if frameId == 0 {
		return fo, nil
	}

	fr, err := GetFrameByIdQuery(tx, frameId)

	if err != nil {
		return FrameOptions{}, err
	}

	fo.Frame = fr

	return fo, nil
}
