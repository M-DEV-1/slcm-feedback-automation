package main

import (
	"log"
	"os"
	"time"

	"github.com/joho/godotenv"
	"slcm-feedback-automation/pkg/automator"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
	
	var username, password string

	env, err := godotenv.Read()
	if err == nil {
		username = env["USERNAME"]
		password = env["PASSWORD"]
	}

	if username == "" {
		username = os.Getenv("USERNAME")
	}
	if password == "" {
		password = os.Getenv("PASSWORD")
	}

	if username == "" || password == "" {
		log.Fatal("Error: USERNAME and PASSWORD must be provided in .env or system environment.")
	}

	// Initialize Automator
	slcm := automator.New(username, password)

	// Authentication
	if err := slcm.Login(); err != nil {
		log.Fatalf("Fatal Login Error: %v", err)
	}

	// Scrape Pending List
	feedbacks, err := slcm.GetPendingFeedbacks()
	if err != nil {
		log.Fatalf("Fatal Scrape Error: %v", err)
	}

	if len(feedbacks) == 0 {
		log.Println("Audit: No pending feedbacks found. Workspace is clean.")
		return
	}

	log.Printf("Plan: Found %d feedbacks. Initiating production-grade automation sequence...\n", len(feedbacks))

	startTime := time.Now()

	// Phase 3: Execution
	successCount := 0
	for _, item := range feedbacks {
		if err := slcm.SubmitFeedback(item); err == nil {
			successCount++
		} else {
			log.Printf("ERROR: Failed to process %s: %v\n", item.Course, err)
		}
		// Respectful delay to simulate human interaction and avoid rate limits
		time.Sleep(1500 * time.Millisecond)
	}

	duration := time.Since(startTime)
	log.Printf("Summary: Processed %d/%d feedbacks successfully in %v.\n", successCount, len(feedbacks), duration)


	// Final Scrape
	log.Println("Verifying final portal state...")
	remaining, err := slcm.GetPendingFeedbacks()
	if err == nil && len(remaining) == 0 {
		log.Println("VERIFIED: All items cleared from portal.")
	} else if err == nil {
		log.Printf("WARNING: %d items still appear as pending on the portal.\n", len(remaining))
	}
}
