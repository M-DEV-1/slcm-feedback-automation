# SLCM Feedback Automation

A Go tool to automate the student feedback process on the MUJ [SLCM Portal](https://mujslcm.jaipur.manipal.edu/)

## Features
- Captures all required ASP.NET state fields.
- **Feedback**: 
    - Selects "YES" for all teaching/course questions.
    - Selects "Yes" for Likert/Subjective dropdowns.
    - Injects positive remarks into the comments section.
- **Verification**: Re-scrapes the portal after execution to confirm all items are cleared.

## Setup
1. Ensure you have Go installed.
2. Create a `.env` file in the root directory:
   ```env
   USERNAME=your_username
   PASSWORD=your_password
   ```

## Usage
### Running directly
```bash
go run cmd/main.go
```

### Building a binary
To compile into a standalone executable:
```bash
go build -o slcm-automation.exe cmd/main.go
```

Run the binary:
```bash
./slcm-automation.exe
```

## Project Structure
- `cmd/main.go`: Application entry point and workflow orchestration.
- `pkg/automator/`: Core logic for portal interaction and form submission.
- `pkg/models/`: Shared data structures.
