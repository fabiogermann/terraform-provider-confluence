package helpers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Client provides a connection to the Confluence API
type Client struct {
	client    *http.Client
	baseURL   *url.URL
	basePath  string
	publicURL *url.URL
}

// NewClientInput provides information to connect to the Confluence API
type NewClientInput struct {
	Site             string
	SiteUseTLS       bool
	PublicSite       string
	PublicSiteUseTLS bool
	Context          string
	Username         string
	Password         string
}

// ErrorResponse describes why a request failed
type ErrorResponse struct {
	StatusCode int    `json:"status_code,omitempty"`
	Message    string `json:"message,omitempty"`
}

// NewClient returns an authenticated client ready to use
func NewClient(input *NewClientInput) *Client {
	publicURL := url.URL{
		Scheme: ifThenElse(input.PublicSiteUseTLS, "https", "http").(string),
		Host:   input.PublicSite,
	}

	// Default
	basePath := input.Context

	baseURL := url.URL{
		Scheme: ifThenElse(input.SiteUseTLS, "https", "http").(string),
		Host:   input.Site,
	}
	baseURL.User = url.UserPassword(input.Username, input.Password)
	return &Client{
		client: &http.Client{
			Timeout: time.Second * 10,
		},
		baseURL:   &baseURL,
		basePath:  basePath,
		publicURL: &publicURL,
	}
}

// GetString uses the client to send a GET request and returns a string
func (c *Client) GetString(path string) (string, error) {
	body := new(bytes.Buffer)
	responseBody, err := c.doRaw("GET", path, "", body)
	if err != nil {
		return "", err
	}
	result := responseBody.String()
	return result, nil
}

// Get uses the client to send a GET request
func (c *Client) Get(path string, result interface{}) error {
	body := new(bytes.Buffer)
	return c.do("GET", path, "", body, result)
}

// Delete uses the client to send a DELETE request
func (c *Client) Delete(path string) error {
	body := new(bytes.Buffer)
	return c.do("DELETE", path, "", body, nil)
}

// Post uses the client to send a POST request
func (c *Client) Post(path string, body interface{}, result interface{}, itemsToRemove []string) error {
	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return err
	}
	if itemsToRemove != nil && len(itemsToRemove) > 0 {
		RemoveKeysFromJSONObjectBytes(&bodyBytes, itemsToRemove)
	}
	b := bytes.NewBuffer(bodyBytes)
	if err != nil {
		return err
	}
	return c.do("POST", path, "application/json", b, result)
}

// PostAbsolute posts to a path relative to the host root, ignoring the
// configured base path. Needed for the Atlassian GraphQL gateway, which lives
// at https://<site>/gateway/api/... and NOT under the wiki context path.
func (c *Client) PostAbsolute(path string, body interface{}, result interface{}) error {
	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return c.doAbsolute("POST", path, "application/json", bytes.NewBuffer(bodyBytes), result)
}

func (c *Client) doAbsolute(method, path, contentType string, body *bytes.Buffer, result interface{}) error {
	fullPath := path
	u, err := c.baseURL.Parse(fullPath)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(method, u.String(), body)
	if err != nil {
		return err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var responseBody string
		var errResponse ErrorResponse
		err = json.NewDecoder(resp.Body).Decode(&errResponse)
		if err != nil {
			responseBody = "Could not decode error"
		} else {
			responseBody = errResponse.String()
		}
		return fmt.Errorf("%s\n\n%s %s\n\n%s", resp.Status, method, fullPath, responseBody)
	}
	resultBuf := new(bytes.Buffer)
	if _, err = resultBuf.ReadFrom(resp.Body); err != nil {
		return err
	}
	return bytesBufferJSON(resultBuf, result)
}

// Put uses the client to send a PUT request
func (c *Client) Put(path string, body interface{}, result interface{}, itemsToRemove []string) error {
	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return err
	}
	if itemsToRemove != nil && len(itemsToRemove) > 0 {
		RemoveKeysFromJSONObjectBytes(&bodyBytes, itemsToRemove)
	}
	b := bytes.NewBuffer(bodyBytes)
	if err != nil {
		return err
	}
	return c.do("PUT", path, "application/json", b, result)
}

func JsonBytesBuffer(body interface{}) (*bytes.Buffer, error) {
	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return bytes.NewBuffer(bodyBytes), nil
}

func bytesBytesBuffer(bodyBytes []byte) *bytes.Buffer {
	return bytes.NewBuffer(bodyBytes)
}

func bytesBufferJSON(bodyBytes *bytes.Buffer, result interface{}) error {
	if result == nil {
		return nil
	}
	reader := bytes.NewReader(bodyBytes.Bytes())
	return json.NewDecoder(reader).Decode(&result)
}

func (c *Client) do(method, path, contentType string, body *bytes.Buffer, result interface{}) error {
	responseBody, err := c.doRaw(method, path, contentType, body)
	if err != nil {
		return err
	}
	return bytesBufferJSON(responseBody, result)
}

// do use the client to send a specified request
func (c *Client) doRaw(method, path, contentType string, body *bytes.Buffer) (*bytes.Buffer, error) {
	fullPath := c.basePath + path
	u, err := c.baseURL.Parse(fullPath)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(method, u.String(), body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Add("X-Atlassian-Token", "nocheck")
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var expectedStatusCode = map[string][]int{
		"POST":   {200, 201},
		"PUT":    {200},
		"GET":    {200},
		"DELETE": {200, 202, 204},
	}
	if !Contains(expectedStatusCode[method], resp.StatusCode) {
		var responseBody string
		var errResponse ErrorResponse
		err = json.NewDecoder(resp.Body).Decode(&errResponse)
		if err != nil {
			responseBody = "Could not decode error"
		} else {
			responseBody = errResponse.String()
		}
		s := body.String()
		return nil, fmt.Errorf("%s\n\n%s %s\n%s\n\n%s",
			resp.Status, method, fullPath, s, responseBody)
	}
	result := new(bytes.Buffer)
	_, err = result.ReadFrom(resp.Body)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (e *ErrorResponse) String() string {
	return fmt.Sprintf("%s\nCode: %d",
		e.Message, e.StatusCode)
}

// URL returns the public URL for a given path
func (c *Client) URL(path string) string {
	u, err := c.publicURL.Parse(path)
	if err != nil {
		return ""
	}
	return u.String()
}
