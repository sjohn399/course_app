package db 

import (
	"database/sql"
	"errors"
)

func CreateUser(tx *sql.Tx, u User, role string, stripeId string) (int, error) {
	userId, err := InsertUserQuery(tx, u, role, stripeId)

	if err != nil {
		return 0, err
	}

	_, err = InsertAccountQuery(tx, userId)

	if err != nil {
		return 0, err
	}

	freeCourses, err := GetFreeCourseIdsQuery(tx) 

	if err != nil {
		return 0, err
	}

	for _, courseId := range freeCourses {
		err = EnrollInCourseQuery(tx, courseId, userId)

		if err != nil {
			return 0, err
		}
	}

	initialDeposit, err := GetCoinAmountForSubscriberLevelQuery(tx, userId)

	if err != nil {
		return 0, err
	}

	err = UpdateAccountBalanceQuery(tx, initialDeposit, userId)

	if err != nil {
		return 0, err
	}

	return userId, nil
}

func CreatePasswordResetToken(tx *sql.Tx, email string) (string, error) {
	user, err := GetUserByEmailQuery(tx, email)

	if err != nil {
		return "", err
	}

	uuid, err := InsertPasswordResetTokenQuery(tx, user.Id)

	if err != nil {
		return "", err
	}

	return uuid, nil
}

func UpdatePassword(tx *sql.Tx, token string, email string, password string) error {
	passwordToken, err := GetPasswordResetTokenQuery(tx, token)

	if err != nil {
		return err
	}

	if passwordToken.Email != email {
		return errors.New("Token email and parameter email do not match")
	}

	err = UpdatePasswordQuery(tx, email, password)

	if err != nil {
		return err
	}

	err = DeletePasswordResetTokenQuery(tx, passwordToken.Id)

	if err != nil {
		return err
	}

	return nil
}
