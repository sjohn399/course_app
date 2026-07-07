package db

import (
	"database/sql"
	"errors"
	"fmt"
) 

type InsufficientFundsError struct {
	AmountNeeded int
}

func (e InsufficientFundsError) Error() string {
	if (e.AmountNeeded == 1) {
		return fmt.Sprintf("Insufficent funds. Need 1 coin.\n")
	} else {
		return fmt.Sprintf("Insufficent funds. Need %v coins.\n", e.AmountNeeded)
	}
}

func UpdateBalance(tx *sql.Tx, cost int, userId int, transactionType string) error {
	err := UpdateAccountBalanceQuery(tx, cost, userId)

	if err != nil {
		return err
	}

	err = InsertAccountTransactionQuery(tx, userId, cost, transactionType)

	if err != nil {
		return err 
	}

	return nil
}

func PurchaseCourse(tx *sql.Tx, courseId int, userId int) error {
	c, err := GetCourseQuery(tx, courseId, userId)

	if err != nil {
		return err
	}

	if c.Id == 0 {
		return errors.New(fmt.Sprintf("No course found for course id %v", courseId))
	}
	
	balance, err := GetAccountBalanceQuery(tx, userId)

	if err != nil {
		return err
	}

	diff := balance - c.Cost

	if diff < 0 {
		return InsufficientFundsError{ AmountNeeded: diff * -1 }
	}

	err = UpdateBalance(tx, c.Cost * -1, userId, COURSE_PURCHASE)

	if err != nil {
		return err
	}

	err = EnrollInCourseQuery(tx, c.Id, userId)

	if err != nil {
		return err
	}

	return nil
}

func PurchaseLecture(tx *sql.Tx, lectureId int, userId int) error {
	l, err := GetLectureQuery(tx, lectureId)

	if err != nil {
		return err
	}

	if l.Id == 0 {
		return errors.New(fmt.Sprintf("No lecture found for lecture id %v", lectureId))
	}

	balance, err := GetAccountBalanceQuery(tx, userId)

	if err != nil {
		return err
	}

	diff := balance - LECTURE_COST

	if diff < 0 {
		return InsufficientFundsError{AmountNeeded: diff * -1}
	}

	err = UpdateBalance(tx, LECTURE_COST*-1, userId, LECTURE_PURCHASE)

	if err != nil {
		return err
	}

	err = EnrollInLectureQuery(tx, lectureId, userId)

	if err != nil {
		return err
	}

	return nil
}

func DepositMonthlyAmountBySubscriberLevel(tx *sql.Tx, userId int) error {
	amt, err := GetCoinAmountForSubscriberLevelQuery(tx, userId)

	if err != nil {
		return err
	}

	err = UpdateBalance(tx, amt, userId, SUBSCRIBER_DEPOSIT)

	if err != nil {
		return err
	}

	return nil
}

