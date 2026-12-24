package client

import (
	"errors"
	"fmt"
	"net/url"
)

// requestError is the error of a request the daemon did not answer. The
// error of net/http names the whole URL: its query is left out, which holds
// values the caller gave, as the env of a task run or a keyword set.
func requestError(path string, err error) error {
	var failed *url.Error
	if errors.As(err, &failed) {
		if target, parseErr := url.Parse(failed.URL); parseErr == nil {
			target.RawQuery = ""
			failed.URL = target.String()
		} else {
			failed.URL = path
		}
	}
	return fmt.Errorf("request OpenSVC daemon %s: %w", path, err)
}
