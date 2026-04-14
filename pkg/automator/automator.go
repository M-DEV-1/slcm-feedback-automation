package automator

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/go-resty/resty/v2"
	"slcm-feedback-automation/pkg/models"
)

// maskUsername redacts part of the username for privacy in logs.
func maskUsername(username string) string {
	if len(username) <= 6 {
		return "***"
	}
	return username[:3] + "***" + username[len(username)-3:]
}

// SlcmAutomator handles interaction with the MUJ SLCM portal.
type SlcmAutomator struct {
	BaseURL string
	Client  *resty.Client
	Config  models.Config
}

// New creates a new SlcmAutomator instance.
func New(username, password string) *SlcmAutomator {
	client := resty.New()
	client.SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/123.0.0.0 Safari/537.36")
	client.SetRedirectPolicy(resty.FlexibleRedirectPolicy(20))

	return &SlcmAutomator{
		BaseURL: "https://mujslcm.jaipur.manipal.edu",
		Client:  client,
		Config: models.Config{
			Username: username,
			Password: password,
		},
	}
}

// Login authenticates the user.
func (a *SlcmAutomator) Login() error {
	log.Printf("Initiating login for %s...\n", maskUsername(a.Config.Username))
	resp, err := a.Client.R().Get(a.BaseURL)
	if err != nil {
		return fmt.Errorf("failed to access login page: %v", err)
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(resp.String()))
	if err != nil {
		return fmt.Errorf("failed to parse login page: %v", err)
	}

	token, ok := doc.Find("input[name='__RequestVerificationToken']").Attr("value")
	if !ok {
		return fmt.Errorf("could not find __RequestVerificationToken on login page")
	}

	loginData := map[string]string{
		"__RequestVerificationToken": token,
		"EmailFor":                   "@muj.manipal.edu",
		"LoginFor":                   "2",
		"UserName":                   a.Config.Username,
		"Password":                   a.Config.Password,
	}

	resp, err = a.Client.R().
		SetHeader("Referer", a.BaseURL).
		SetHeader("Origin", a.BaseURL).
		SetFormData(loginData).
		Post(a.BaseURL)
	if err != nil {
		return fmt.Errorf("login request failed: %v", err)
	}

	body := resp.String()
	if strings.Contains(body, "Sign Out") || strings.Contains(body, "Logout") || strings.Contains(body, "Dashboard") {
		log.Println("Login successful.")
		return nil
	}

	return fmt.Errorf("login failed: credentials rejected or portal error (Status: %d)", resp.StatusCode())
}

// GetPendingFeedbacks scrapes the feedback list for pending items.
func (a *SlcmAutomator) GetPendingFeedbacks() ([]models.FeedbackItem, error) {
	feedbackURL := a.BaseURL + "/Student/Survey/FeedbackList"
	resp, err := a.Client.R().Get(feedbackURL)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch feedback list: %v", err)
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(resp.String()))
	if err != nil {
		return nil, fmt.Errorf("failed to parse feedback list: %v", err)
	}

	var feedbacks []models.FeedbackItem
	doc.Find("table#kt_ViewTable tbody tr").Each(func(i int, s *goquery.Selection) {
		cols := s.Find("td")
		if cols.Length() >= 5 {
			statusCell := cols.Eq(4)
			link := statusCell.Find("a:contains('Pending')")
			if link.Length() > 0 {
				href, exists := link.Attr("href")
				if !exists || href == "" {
					log.Printf("Warning: Pending link found at row %d but missing 'href' attribute\n", i)
					return
				}

				courseName := strings.TrimSpace(cols.Eq(2).Text())
				facultyName := strings.TrimSpace(cols.Eq(3).Text())

				if courseName == "" {
					courseName = "Unknown Course"
				}

				feedbacks = append(feedbacks, models.FeedbackItem{
					URL:     href,
					Course:  courseName,
					Faculty: facultyName,
				})
			}
		}
	})

	return feedbacks, nil
}

// SubmitFeedback handles the full submission cycle for a single feedback item.
func (a *SlcmAutomator) SubmitFeedback(item models.FeedbackItem) error {
	fullURL := a.BaseURL + item.URL
	log.Printf("Automating feedback for %s [%s]...\n", item.Course, item.Faculty)

	resp, err := a.Client.R().Get(fullURL)
	if err != nil {
		return fmt.Errorf("failed to fetch feedback page: %v", err)
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(resp.String()))
	if err != nil {
		return fmt.Errorf("failed to parse feedback page: %v", err)
	}

	formData := make(map[string]string)
	doc.Find("#kt-form input, #kt-form textarea, #kt-form select").Each(func(i int, s *goquery.Selection) {
		name, _ := s.Attr("name")
		if name == "" {
			name, _ = s.Attr("id")
		}
		if name == "" {
			return
		}

		val, _ := s.Attr("value")
		// For textareas, use text() if value is empty
		if s.Is("textarea") && val == "" {
			val = strings.TrimSpace(s.Text())
		}
		
		formData[name] = val
	})

	qnsStr := formData["QnsStr"]
	if qnsStr == "" {
		return fmt.Errorf("missing mandatory 'QnsStr' field for %s", item.Course)
	}

	if formData["__RequestVerificationToken"] == "" {
		return fmt.Errorf("missing mandatory CSRF token for %s", item.Course)
	}

	var ansParts []string

	// 2. Intelligent Answer Construction (Positive Strategy)
	
	// 2a. Handle Radio Questions (Binary YES/NO)
	doc.Find("input.yescheck[type='radio']").Each(func(i int, s *goquery.Selection) {
		val, exists := s.Attr("value")
		if exists && val != "" {
			ansParts = append(ansParts, val+"#true")
		}
	})

	// 2b. Handle Select Dropdowns (Subjective YES/NO)
	doc.Find("select").Each(func(i int, s *goquery.Selection) {
		onchange, exists := s.Attr("onchange")
		if exists && strings.Contains(onchange, "OnSelect") {
			parts := strings.Split(onchange, "'")
			if len(parts) >= 2 {
				valPrefix := parts[1]
				ansParts = append(ansParts, valPrefix+"#Y")
				
				name, _ := s.Attr("name")
				if name == "" {
					name, _ = s.Attr("id")
				}
				if name != "" {
					formData[name] = "Y"
				}
			}
		}
	})

	if len(ansParts) == 0 {
		return fmt.Errorf("no answers could be constructed for %s", item.Course)
	}

	ansStr := strings.Join(ansParts, ",") + ","
	formData["AnsStr"] = ansStr
	
	// Set common comment field names for maximum coverage
	comment := "Excellent course and teaching methodology. Very helpful and insightful."
	formData["Remarks"] = comment
	formData["Comments"] = comment
	formData["Description"] = comment
	formData["txtRemarks"] = comment

	// Important: The portal expects a specific JSON format
	validateURL := a.BaseURL + "/Student/Survey/GetFeedValidate"
	payload := map[string]string{
		"QnsStr": qnsStr,
		"AnsStr": ansStr,
	}
	
	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal validation payload: %v", err)
	}
	
	_, err = a.Client.R().
		SetHeader("Content-Type", "application/json; charset=utf-8").
		SetBody(jsonData).
		Post(validateURL)
	if err != nil {
		log.Printf("Warning: GetFeedValidate failed: %v\n", err)
	}

	submitURL := a.BaseURL + "/Student/Survey/Feedback"
	resp, err = a.Client.R().
		SetHeader("Referer", fullURL).
		SetFormData(formData).
		Post(submitURL)
	if err != nil {
		return fmt.Errorf("submission request failed: %v", err)
	}

	finalURL := resp.RawResponse.Request.URL.String()
	bodyLower := strings.ToLower(resp.String())
	
	if strings.Contains(finalURL, "FeedbackList") || strings.Contains(bodyLower, "success") || resp.StatusCode() == http.StatusOK {
		log.Printf("SUCCESS: Completed %s\n", item.Course)
		return nil
	}

	return fmt.Errorf("submission verification failed (Final URL: %s)", finalURL)
}
