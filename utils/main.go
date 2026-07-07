package utils

import (
	"os"
	"log"
	"fmt"
	"runtime/debug"
	"strings"
	"strconv"
)

const PROD = "prod"
const DEV = "dev"

func LogErrorsV2(errs *[]error) {
	if len(*errs) < 1 {
		return
	}

	e := *errs
	for i := 0; i < len(e); i++ {
		log.Println((*errs)[i].Error())
	}

	log.Printf("Stack trace: %s\n", debug.Stack())
}

func LogErrors(fName string, errs *[]error) {
	if len(*errs) < 1 {
		return
	}

	log.Println(fName)
	log.Println("")

	e := *errs
	for i := 0; i < len(e); i++ {
		log.Println((*errs)[i].Error())
	}

	log.Printf("Stack trace: %s\n", debug.Stack())
}

func LoadEnvironmentVariables(validateFn func() bool, devPath string) {
	env := os.Getenv("ENV")

	if env == PROD {
		// In production, environment variables are set via deployment platform
		// (fly.io env vars and secrets), so just validate they exist
		result := validateFn()

		if result {
			return
		} else {
			log.Fatalf("Required environment variables not present\n")
		}
	}

	var envFile string

	if env == DEV {
		envFile = fmt.Sprintf("%v/.env.development", devPath)
	} else {
		log.Fatal("Unknown environment")
	}

	data, err := os.ReadFile(envFile)

	if err != nil {
		log.Fatal(err)
	}

	pairs := strings.Split(string(data), "\n")

	for i := 0; i < len(pairs) - 1; i++ {
		before, after, _ := strings.Cut(pairs[i], ":")

		key :=  strings.TrimSpace(before)
		value := strings.TrimSpace(after)

		os.Setenv(key, value)
	}
}

func ParseBoolPtr(value string) (*bool, error) {
	if value == "" {
		return nil, nil
	}

	boolVal, err := strconv.ParseBool(value)

	if err != nil {
		return nil, err
	}

	return &boolVal, nil
}
