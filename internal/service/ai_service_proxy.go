package service

import "net/http"

// SetHTTPClient کلاینت HTTP متصل به مدیر پروکسی پویا را روی کلاینت داخلی هوش مصنوعی اعمال می‌کند.
func (s *AIService) SetHTTPClient(httpClient *http.Client) {
	if httpClient == nil {
		return
	}
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	if c != nil {
		c.SetHTTPClient(httpClient)
	}
}