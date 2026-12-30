package httpclient

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/wangzhezhidao/robot-agent/pkg/utils"
)

type Client struct {
	BaseURL    string
	AuthToken  string
	HTTPClient *http.Client
}

func drainAndCloseResponse(body io.ReadCloser) error {
	_, readErr := io.Copy(io.Discard, body)
	closeErr := body.Close()
	return errors.Join(readErr, closeErr)
}

func NewClient(baseURL, authToken string) *Client {
	return &Client{
		BaseURL:   baseURL,
		AuthToken: authToken,
		HTTPClient: &http.Client{
			//忽略证书验证
			Transport: &http.Transport{
				TLSClientConfig: nil,
			},
		},
	}
}

func NewClientUpFile(baseURL, authToken string) *Client {
	dialer := &net.Dialer{
		Timeout:   3 * time.Minute,
		KeepAlive: 3 * time.Minute,
	}
	return &Client{
		BaseURL:   baseURL,
		AuthToken: authToken,
		HTTPClient: &http.Client{
			Transport: &http.Transport{
				DialContext:           dialer.DialContext,
				ResponseHeaderTimeout: 6 * time.Minute,
				TLSHandshakeTimeout:   15 * time.Second,
				TLSClientConfig:       nil,
			},
		},
	}
}

// ak-login
func (c *Client) LoginByAK(accessKey, secretKey string) (LoginResponse, error) {
	request := map[string]any{
		"accessKeyID": accessKey,
		"secretKey":   secretKey,
	}

	jsonRequest, err := json.Marshal(request)
	resp, err := c.HTTPClient.Post(fmt.Sprintf("%s/api/v1/iam/auth/ak-login", c.BaseURL), "application/json", bytes.NewReader(jsonRequest))
	if err != nil {
		return LoginResponse{}, err
	}

	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return LoginResponse{}, fmt.Errorf("login failed with status: %s", resp.Status)
	}
	var loginResp CommonResponse[LoginResponse]
	err = ExtractDataFromResponse(resp.Body, &loginResp)
	if err != nil {
		return LoginResponse{}, err
	}
	return loginResp.Data, nil
}

func (c *Client) ListTasks(req TaskListReq) ([]*ListTasksItem, int64, error) {
	url := fmt.Sprintf("%s/api/v1/data/task?page=%d&size=%d&keywords=%s&collectorID=%d",
		c.BaseURL, req.Page, req.Size, req.Keywords, req.CollectorID)

	httpReq, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	httpReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.AuthToken))
	resp, err := c.HTTPClient.Do(httpReq)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	buf := new(bytes.Buffer)
	_, err = buf.ReadFrom(resp.Body)
	if err != nil {
		return nil, 0, err
	}
	//重新读取body
	resp.Body = io.NopCloser(bytes.NewReader(buf.Bytes()))

	var listResp CommonResponse[ListResponse[*ListTasksItem]]
	err = ExtractDataFromResponse(resp.Body, &listResp)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("list tasks failed with status:%s because %s", resp.Status, listResp.Message)
	}
	return listResp.Data.Data, listResp.Data.Total, nil
}

func (c *Client) ListEquipInsts(req EquipInsReq) ([]*ListEquipInstsItem, int64, error) {
	url := fmt.Sprintf("%s/api/v1/equipment/instance?page=%d&size=%d&keywords=%s&userId=%d",
		c.BaseURL, req.Page, req.Size, req.Keywords, req.UserID)
	httpReq, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	httpReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.AuthToken))
	resp, err := c.HTTPClient.Do(httpReq)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	var listResp CommonResponse[ListResponse[*ListEquipInstsItem]]
	err = ExtractDataFromResponse(resp.Body, &listResp)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("list equipment instances failed with status:%s because %s", resp.Status, listResp.Message)
	}
	return listResp.Data.Data, listResp.Data.Total, nil
}

func (c *Client) PushTaskFileV3(filePath string, equipInstID, taskId uint, isClosed *bool, ch chan utils.ProgressBar) error {
	fileStat, err := os.Stat(filePath)
	if err != nil {
		return err
	}

	blockSize := int64(3 * 1024 * 1024)
	//计算文件分块数量
	size := fileStat.Size()
	steps := size / blockSize
	if size%(blockSize) != 0 {
		steps++
	}

	uploadUrl := fmt.Sprintf("%s/api/v1/data/task/%d/task-file/upload", c.BaseURL, taskId)

	startReqQuery := map[string]interface{}{
		"filename":            fileStat.Name(),
		"equipmentInstanceID": equipInstID,
		//"partNumber":          1,
		//"partCount": steps,
		"action": "start",
	}

	startUrlWithQuery, err := EncodeUrlWithQuery(uploadUrl, startReqQuery)
	if err != nil {
		return err
	}
	startReq, err := http.NewRequest(http.MethodPost, startUrlWithQuery, nil)
	if err != nil {
		return err
	}
	startReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.AuthToken))

	startResp, err := c.HTTPClient.Do(startReq)
	if err != nil {
		return err
	}
	var resp CommonResponse[UploadFileResponse]
	decodeErr := ExtractDataFromResponse(startResp.Body, &resp)
	bodyErr := drainAndCloseResponse(startResp.Body)
	if decodeErr != nil {
		if bodyErr != nil {
			return fmt.Errorf("decode start upload response: %w", errors.Join(decodeErr, bodyErr))
		}
		return decodeErr
	}
	if bodyErr != nil {
		return fmt.Errorf("finish start upload response: %w", bodyErr)
	}
	if startResp.StatusCode != http.StatusOK {
		return fmt.Errorf("start upload failed with status:%s because %s", startResp.Status, resp.Message)
	}
	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	for i := int64(0); i < steps; i++ {
		//fmt.Println("uploading file", file.Name(), "part", i+1, "of", steps)
		if isClosed != nil && *isClosed {
			return fmt.Errorf("uploader is closed, cannot upload  part %d", i+1)
		}

		start := i * (blockSize)
		end := start + (blockSize)
		if end > size {
			end = size
		}
		partReqQuery := map[string]interface{}{
			"filename":            fileStat.Name(),
			"equipmentInstanceID": equipInstID,
			"partNumber":          i + 1,
			"partCount":           steps,
			"action":              "upload",
			"uploadId":            resp.Data.UploadId,
		}
		partUrlWithQuery, err := EncodeUrlWithQuery(uploadUrl, partReqQuery)
		if err != nil {
			return err
		}

		partReader := io.NewSectionReader(file, start, end-start)
		partReq, err := http.NewRequest(http.MethodPost, partUrlWithQuery, partReader)
		if err != nil {
			return err
		}
		partReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.AuthToken))
		partResp, err := c.HTTPClient.Do(partReq)
		if err != nil {
			return err
		}

		bodyErr := drainAndCloseResponse(partResp.Body)
		if partResp.StatusCode != http.StatusOK {
			if bodyErr != nil {
				return fmt.Errorf("upload part %d failed with status:%s; finish response: %w", i+1, partResp.Status, bodyErr)
			}
			return fmt.Errorf("upload part %d failed with status:%s", i+1, partResp.Status)
		}
		if bodyErr != nil {
			return fmt.Errorf("finish upload part %d response: %w", i+1, bodyErr)
		}

		if ch != nil {
			ch <- utils.ProgressBar{Current: end, Total: size, Description: fileStat.Name()}
		}
	}
	return nil

}

func (c *Client) ListTaskFiles(req TaskFilesReq) ([]*TaskFileItem, int64, error) {
	url := fmt.Sprintf("%s/api/v1/data/task/%d/task-file?page=1&size=30000", c.BaseURL, req.TaskID)
	//
	httpReq, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	httpReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.AuthToken))
	resp, err := c.HTTPClient.Do(httpReq)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	buf := new(bytes.Buffer)
	_, err = buf.ReadFrom(resp.Body)
	if err != nil {
		return nil, 0, err
	}
	//重新读取body
	resp.Body = io.NopCloser(bytes.NewReader(buf.Bytes()))

	var listResp CommonResponse[ListResponse[*TaskFileItem]]
	err = ExtractDataFromResponse(resp.Body, &listResp)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("list tasks failed with status:%s because %s", resp.Status, listResp.Message)
	}
	return listResp.Data.Data, listResp.Data.Total, nil
}
