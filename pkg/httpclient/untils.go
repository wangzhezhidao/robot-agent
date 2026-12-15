package httpclient

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
)

func ExtractDataFromResponse[D any](respBody io.Reader, data *D) error {
	jsonDecoder := json.NewDecoder(respBody)
	//jsonDecoder.DisallowUnknownFields()
	if err := jsonDecoder.Decode(data); err != nil {
		return err
	}
	return nil
}

func EncodeUrlWithQuery(baseURL string, queryParams map[string]interface{}) (string, error) {
	parsedURL, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}
	q := parsedURL.Query()
	for key, value := range queryParams {
		q.Set(key, fmt.Sprintf("%v", value))
	}
	parsedURL.RawQuery = q.Encode()
	return parsedURL.String(), nil
}
