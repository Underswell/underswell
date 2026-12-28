package installcli

import "errors"

// LoadLimits reads the record of dir: empty when there is none; a record parseLimits refuses is an error.
func LoadLimits(dir string) (string, error) {
	word, err := loadWord(dir, limitsRecord, limitsPattern)
	if err == nil && word != "" {
		if _, err = parseLimits(word); err != nil {
			return "", errors.New("the limits record breaks a rule: " + err.Error() + "; underswell limits replaces it")
		}
	}
	return word, err
}

// SaveLimits records the limits word in dir, whole; "default" removes the record.
func SaveLimits(dir, word string) (string, error) {
	if word == "default" {
		return "", saveWord(dir, limitsRecord, "")
	}
	whole, err := parseLimits(word)
	if err != nil {
		return "", err
	}
	return whole, saveWord(dir, limitsRecord, whole)
}
