package catalog

// This file holds the hand-written knowledge Pathfinder adds on top of the
// skill graph. Skills are named exactly as in skills.json; New checks every
// name, so a typo fails at startup (and in tests), not at request time.

// roleData lists goal roles and stack bundles. Keywords match free-text goals.
var roleData = []roleSpec{
	{Key: "go-backend", Name: "Go backend developer", Kind: "role",
		Keywords: []string{"go", "golang", "backend go", "go backend", "go developer"},
		Skills:   []string{"Golang", "REST API", "SQL", "PostgreSQL", "Docker", "Git", "Linux", "Microservices", "Redis", "GitHub Actions", "JWT"}},
	{Key: "react-frontend", Name: "Frontend developer (React)", Kind: "role",
		Keywords: []string{"frontend", "front-end", "react", "ui developer"},
		Skills:   []string{"HTML", "CSS", "JavaScript", "TypeScript", "React.js", "Tailwind", "Vite", "Jest", "Git", "REST API"}},
	{Key: "fullstack-ts", Name: "Full-stack TypeScript developer", Kind: "role",
		Keywords: []string{"full-stack", "fullstack", "full stack", "typescript", "next.js", "nextjs"},
		Skills:   []string{"TypeScript", "Node.js", "Nest.js", "React.js", "Next.js", "PostgreSQL", "Docker", "Git", "REST API", "Jest"}},
	{Key: "devops", Name: "DevOps engineer", Kind: "role",
		Keywords: []string{"devops", "platform engineer", "sre", "infrastructure", "cloud engineer", "kubernetes"},
		Skills:   []string{"Linux", "Bash", "Git", "Docker", "Kubernetes", "Terraform", "AWS", "GitHub Actions", "Grafana"}},
	{Key: "python-data", Name: "Python data engineer", Kind: "role",
		Keywords: []string{"data engineer", "data engineering", "etl", "pipelines", "analytics engineer"},
		Skills:   []string{"Python", "SQL", "PostgreSQL", "Pandas", "Data Engineering", "Docker", "AWS S3", "Git"}},
	{Key: "ai-engineer", Name: "AI engineer", Kind: "role",
		Keywords: []string{"ai engineer", "llm", "rag", "genai", "machine learning engineer", "agents"},
		Skills:   []string{"Python", "AI Engineering", "Prompt Engineering", "RAG", "OpenAI API", "LangChain", "FastAPI", "Docker"}},
	{Key: "flutter-mobile", Name: "Mobile developer (Flutter)", Kind: "role",
		Keywords: []string{"flutter", "mobile", "dart", "cross-platform app"},
		Skills:   []string{"Dart", "Flutter", "Mobile", "Firebase", "REST API", "Git"}},
	{Key: "qa-automation", Name: "QA automation engineer", Kind: "role",
		Keywords: []string{"qa", "test automation", "automation testing", "sdet", "playwright"},
		Skills:   []string{"QA", "Automation Testing", "JavaScript", "TypeScript", "Playwright", "Postman", "GitHub Actions", "Git"}},
	{Key: "java-spring", Name: "Java backend developer (Spring)", Kind: "role",
		Keywords: []string{"java", "spring", "spring boot", "jvm backend"},
		Skills:   []string{"Java", "Spring Boot", "SQL", "PostgreSQL", "REST API", "Docker", "Microservices", "RabbitMQ", "Git"}},
	{Key: "python-backend", Name: "Python backend developer", Kind: "role",
		Keywords: []string{"python backend", "django", "fastapi", "python developer"},
		Skills:   []string{"Python", "FastAPI", "Django", "SQL", "PostgreSQL", "REST API", "Docker", "Redis", "Git"}},
}

// prereqData lists hard prerequisites: skill -> skills that must come first.
var prereqData = map[string][]string{
	"TypeScript":         {"JavaScript"},
	"Node.js":            {"JavaScript"},
	"Express.js":         {"Node.js"},
	"Nest.js":            {"TypeScript", "Node.js"},
	"React.js":           {"JavaScript", "HTML", "CSS"},
	"Vue.js":             {"JavaScript", "HTML", "CSS"},
	"Angular":            {"TypeScript", "HTML", "CSS"},
	"Next.js":            {"React.js", "Node.js"},
	"React Native":       {"React.js"},
	"Tailwind":           {"CSS", "HTML"},
	"Jest":               {"JavaScript"},
	"Cypress":            {"JavaScript"},
	"Playwright":         {"Automation Testing"},
	"Automation Testing": {"QA"},
	"PostgreSQL":         {"SQL"},
	"MySQL":              {"SQL"},
	"Docker":             {"Linux"},
	"Kubernetes":         {"Docker", "Linux"},
	"Terraform":          {"Git"},
	"GitHub Actions":     {"Git"},
	"Grafana":            {"Linux"},
	"AWS Lambda":         {"AWS"},
	"AWS S3":             {"AWS"},
	"Microservices":      {"REST API", "Docker"},
	"JWT":                {"REST API"},
	"Laravel":            {"PHP"},
	"Django":             {"Python"},
	"Flask":              {"Python"},
	"FastAPI":            {"Python", "REST API"},
	"Pandas":             {"Python"},
	"Spring Boot":        {"Java"},
	"Flutter":            {"Dart"},
	"LangChain":          {"Python", "Prompt Engineering"},
	"RAG":                {"Prompt Engineering"},
	"AI Engineering":     {"Prompt Engineering"},
	"Data Engineering":   {"SQL"},
}

// transferData says which known skills make a target skill cheaper.
// A skip means the target is covered; a fast-track means only the differences are taught.
var transferData = []transferSpec{
	// Databases.
	{From: []string{"MySQL", "MSSQL", "Oracle", "SQLite"}, To: "PostgreSQL", Kind: FastTrack,
		Note: "same relational model and SQL; learn Postgres types, JSONB and tooling"},
	{From: []string{"PostgreSQL", "MSSQL", "Oracle", "SQLite"}, To: "MySQL", Kind: FastTrack,
		Note: "same relational model and SQL; learn MySQL engines and quirks"},
	{From: []string{"PostgreSQL", "MySQL", "MSSQL", "Oracle", "SQLite"}, To: "SQL", Kind: Skip,
		Note: "you write SQL daily already"},
	{From: []string{"MongoDB"}, To: "Redis", Kind: FastTrack, Note: "you know NoSQL data modelling"},

	// Languages.
	{From: []string{"JavaScript"}, To: "TypeScript", Kind: FastTrack, Note: "TypeScript is JavaScript plus types"},
	{From: []string{"TypeScript"}, To: "JavaScript", Kind: Skip, Note: "TypeScript includes JavaScript"},
	{From: []string{"Java"}, To: "Kotlin", Kind: FastTrack, Note: "same JVM and libraries; learn null safety and idioms"},
	{From: []string{"Kotlin", "C#"}, To: "Java", Kind: FastTrack, Note: "same object model; learn Java syntax and tooling"},
	{From: []string{"Java"}, To: "C#", Kind: FastTrack, Note: "very similar language; learn .NET tooling and LINQ"},
	{From: []string{"PHP", "Python", "JavaScript", "TypeScript", "Java", "C#", "C++", "Kotlin", "Dart"}, To: "Golang", Kind: FastTrack,
		Note: "skip programming basics; learn Go's types, errors, interfaces and goroutines"},
	{From: []string{"PHP", "JavaScript", "TypeScript", "Java", "C#", "Golang", "Kotlin"}, To: "Python", Kind: FastTrack,
		Note: "skip programming basics; learn Python's idioms and packaging"},
	{From: []string{"Python", "PHP", "Java", "C#", "Golang"}, To: "JavaScript", Kind: FastTrack,
		Note: "skip programming basics; learn the event loop, closures and the DOM"},
	{From: []string{"JavaScript", "TypeScript", "Java", "Kotlin", "C#"}, To: "Dart", Kind: FastTrack,
		Note: "C-style syntax you know; learn Dart's null safety and async"},

	// Web frameworks and APIs.
	{From: []string{"Laravel", "Django", "Express.js", "Spring Boot", "FastAPI", "Flask", "Nest.js", ".NET Core"}, To: "REST API", Kind: Skip,
		Note: "you build REST APIs with a framework already"},
	{From: []string{"Laravel", "Django", "Express.js", "Spring Boot", "Flask", "Nest.js"}, To: "FastAPI", Kind: FastTrack,
		Note: "routing, validation and middleware map one to one"},
	{From: []string{"Laravel", "Express.js", "Spring Boot", "FastAPI", "Flask", "Nest.js"}, To: "Django", Kind: FastTrack,
		Note: "an MVC framework with an ORM, like the one you know"},
	{From: []string{"Express.js", "Laravel", "Spring Boot"}, To: "Nest.js", Kind: FastTrack,
		Note: "controllers, modules and DI work like frameworks you know"},
	{From: []string{"Express.js"}, To: "Node.js", Kind: Skip, Note: "you run Node.js through Express already"},
	{From: []string{"Laravel", "Django", "Express.js", "Spring Boot", "Nest.js", "FastAPI"}, To: "Microservices", Kind: FastTrack,
		Note: "you know HTTP services; learn service boundaries and messaging"},

	// Frontend.
	{From: []string{"Vue.js", "Angular"}, To: "React.js", Kind: FastTrack, Note: "components and state you know; learn JSX and hooks"},
	{From: []string{"React.js", "Angular"}, To: "Vue.js", Kind: FastTrack, Note: "components and state you know; learn the Vue template syntax"},
	{From: []string{"React.js"}, To: "React Native", Kind: FastTrack, Note: "same React; learn native components and the build chain"},
	{From: []string{"React.js"}, To: "Next.js", Kind: FastTrack, Note: "it is React; learn routing, server components and rendering modes"},
	{From: []string{"Bootstrap"}, To: "Tailwind", Kind: FastTrack, Note: "CSS frameworks you know; learn utility-first classes"},
	{From: []string{"Jest"}, To: "Cypress", Kind: FastTrack, Note: "you write JS tests; learn browser-driven tests"},

	// DevOps and cloud.
	{From: []string{"Jenkins", "GitLab", "Azure DevOps"}, To: "GitHub Actions", Kind: FastTrack, Note: "CI pipelines you know; learn workflow YAML and actions"},
	{From: []string{"GitLab", "GitHub Actions"}, To: "Git", Kind: Skip, Note: "you work in Git every day"},
	{From: []string{"Google Cloud", "Azure"}, To: "AWS", Kind: FastTrack, Note: "cloud concepts carry over; learn AWS names and IAM"},
	{From: []string{"AWS", "Azure"}, To: "Google Cloud", Kind: FastTrack, Note: "cloud concepts carry over; learn GCP names and IAM"},
	{From: []string{"Bash"}, To: "Linux", Kind: FastTrack, Note: "you script the shell; learn processes, permissions and services"},
	{From: []string{"Linux"}, To: "Bash", Kind: FastTrack, Note: "you live in the shell; learn scripting"},
	{From: []string{"Kubernetes"}, To: "Docker", Kind: Skip, Note: "you run containers through Kubernetes"},

	// Testing.
	{From: []string{"Selenium", "Cypress"}, To: "Playwright", Kind: FastTrack, Note: "browser automation you know; learn Playwright's locators and runner"},
	{From: []string{"Selenium", "Cypress", "Playwright"}, To: "Automation Testing", Kind: Skip, Note: "you automate tests already"},

	// AI.
	{From: []string{"OpenAI API"}, To: "Prompt Engineering", Kind: FastTrack, Note: "you call LLMs already; learn prompt patterns"},
	{From: []string{"LangChain"}, To: "RAG", Kind: FastTrack, Note: "you build LLM chains; learn retrieval and chunking"},
}

// kindData sets the step template for skills. Skills not listed use "tool".
var kindData = map[string]string{
	"Golang": "language", "Python": "language", "JavaScript": "language", "TypeScript": "language",
	"Java": "language", "Kotlin": "language", "C#": "language", "PHP": "language", "Dart": "language",
	"C++": "language",

	"React.js": "framework", "Vue.js": "framework", "Angular": "framework", "Next.js": "framework",
	"Nest.js": "framework", "Express.js": "framework", "Laravel": "framework", "Django": "framework",
	"Flask": "framework", "FastAPI": "framework", "Spring Boot": "framework", "Flutter": "framework",
	"React Native": "framework", ".NET Core": "framework", "Node.js": "framework", "Tailwind": "framework",

	"SQL": "database", "PostgreSQL": "database", "MySQL": "database", "MSSQL": "database",
	"Oracle": "database", "SQLite": "database", "MongoDB": "database", "Redis": "database", "NoSQL": "database",

	"AWS": "cloud", "AWS Lambda": "cloud", "AWS S3": "cloud", "Azure": "cloud", "Google Cloud": "cloud",

	"QA": "testing", "Automation Testing": "testing", "Playwright": "testing", "Cypress": "testing",
	"Jest": "testing", "Selenium": "testing", "Postman": "testing",

	"REST API": "concept", "Microservices": "concept", "JWT": "concept", "GraphQL": "concept",
	"API": "concept", "Data Engineering": "concept", "AI Engineering": "concept", "RAG": "concept",
	"Prompt Engineering": "concept", "Machine Learning": "concept", "Mobile": "concept",
}

// templateData holds generic ≤20-minute steps per skill kind. {skill} and {from}
// are filled in when the path is built.
var templateData = map[string]stepTemplates{
	"language": {
		Full: []stepSpec{
			{Key: "setup", Title: "Install {skill} and run hello world", Minutes: 15, Kind: "do"},
			{Key: "syntax", Title: "Variables, types and control flow in {skill}", Minutes: 20, Kind: "read"},
			{Key: "collections", Title: "Collections and iteration in {skill}", Minutes: 20, Kind: "do"},
			{Key: "functions", Title: "Functions, errors and modules in {skill}", Minutes: 20, Kind: "read"},
			{Key: "idioms", Title: "Idiomatic {skill}: read and change a small open-source file", Minutes: 20, Kind: "do"},
			{Key: "kata", Title: "Solve one kata in {skill} with tests", Minutes: 20, Kind: "build"},
		},
		Fast: []stepSpec{
			{Key: "map", Title: "{from} → {skill}: map the concepts you already know", Minutes: 15, Kind: "read"},
			{Key: "different", Title: "What {skill} does differently from {from}", Minutes: 20, Kind: "read"},
			{Key: "port", Title: "Port a small {from} function to {skill}", Minutes: 20, Kind: "do"},
			{Key: "kata", Title: "Solve one kata in {skill} with tests", Minutes: 20, Kind: "build"},
		},
	},
	"framework": {
		Full: []stepSpec{
			{Key: "scaffold", Title: "Scaffold a {skill} project and run it", Minutes: 15, Kind: "do"},
			{Key: "core", Title: "{skill} core concepts tour", Minutes: 20, Kind: "read"},
			{Key: "feature", Title: "Build one small feature in {skill}", Minutes: 20, Kind: "build"},
			{Key: "test", Title: "Write a test for that {skill} feature", Minutes: 20, Kind: "do"},
		},
		Fast: []stepSpec{
			{Key: "map", Title: "{from} → {skill}: where things live", Minutes: 15, Kind: "read"},
			{Key: "feature", Title: "Rebuild a {from} feature you know in {skill}", Minutes: 20, Kind: "build"},
		},
	},
	"database": {
		Full: []stepSpec{
			{Key: "run", Title: "Run {skill} locally and connect a client", Minutes: 15, Kind: "do"},
			{Key: "model", Title: "Model a small schema in {skill}", Minutes: 20, Kind: "do"},
			{Key: "query", Title: "Query, index and explain in {skill}", Minutes: 20, Kind: "read"},
			{Key: "app", Title: "Read and write {skill} from code", Minutes: 20, Kind: "build"},
		},
		Fast: []stepSpec{
			{Key: "diff", Title: "{from} vs {skill}: types, quirks and tooling", Minutes: 15, Kind: "read"},
			{Key: "app", Title: "Point a {from} schema at {skill} and fix what breaks", Minutes: 20, Kind: "do"},
		},
	},
	"cloud": {
		Full: []stepSpec{
			{Key: "account", Title: "{skill}: accounts, regions and free tier limits", Minutes: 15, Kind: "read"},
			{Key: "iam", Title: "{skill} identity and permissions basics", Minutes: 20, Kind: "read"},
			{Key: "deploy", Title: "Deploy one tiny thing on {skill}", Minutes: 20, Kind: "build"},
			{Key: "cleanup", Title: "Check the {skill} bill and tear it down", Minutes: 10, Kind: "check"},
		},
		Fast: []stepSpec{
			{Key: "names", Title: "{from} → {skill}: service name map", Minutes: 15, Kind: "read"},
			{Key: "deploy", Title: "Deploy one tiny thing on {skill}", Minutes: 20, Kind: "build"},
		},
	},
	"testing": {
		Full: []stepSpec{
			{Key: "setup", Title: "Set up {skill} in a sample project", Minutes: 15, Kind: "do"},
			{Key: "first", Title: "Write your first {skill} test", Minutes: 20, Kind: "do"},
			{Key: "ci", Title: "Run {skill} in CI", Minutes: 20, Kind: "build"},
		},
		Fast: []stepSpec{
			{Key: "map", Title: "{from} → {skill}: same tests, new API", Minutes: 15, Kind: "read"},
			{Key: "port", Title: "Port one {from} test to {skill}", Minutes: 20, Kind: "do"},
		},
	},
	"concept": {
		Full: []stepSpec{
			{Key: "explain", Title: "{skill}: the idea in one page", Minutes: 15, Kind: "read"},
			{Key: "example", Title: "Study a real {skill} example", Minutes: 20, Kind: "read"},
			{Key: "apply", Title: "Apply {skill} in a small exercise", Minutes: 20, Kind: "build"},
		},
		Fast: []stepSpec{
			{Key: "gaps", Title: "{skill}: what's new given you know {from}", Minutes: 15, Kind: "read"},
			{Key: "apply", Title: "Apply {skill} in a small exercise", Minutes: 20, Kind: "build"},
		},
	},
	"tool": {
		Full: []stepSpec{
			{Key: "install", Title: "Get {skill} running: the official quick start", Minutes: 20, Kind: "do"},
			{Key: "daily", Title: "The {skill} commands you will use daily", Minutes: 20, Kind: "read"},
			{Key: "apply", Title: "Use {skill} on a small project of yours", Minutes: 20, Kind: "build"},
		},
		Fast: []stepSpec{
			{Key: "map", Title: "{from} → {skill}: what changes", Minutes: 15, Kind: "read"},
			{Key: "apply", Title: "Use {skill} on a small project of yours", Minutes: 20, Kind: "build"},
		},
	},
}

// brushUp steps are for skills the developer has at level 1–2.
var brushUpData = []stepSpec{
	{Key: "refresh", Title: "Refresh {skill}: skim the docs' core section", Minutes: 15, Kind: "read"},
	{Key: "practice", Title: "Practice {skill} on one real task", Minutes: 20, Kind: "do"},
}

// curatedData overrides the templates for skills where better steps exist.
var curatedData = map[string]stepTemplates{
	"Golang": {
		Full: []stepSpec{
			{Key: "tour-basics", Title: "A Tour of Go: basics", Minutes: 20, Kind: "do", Resource: "https://go.dev/tour/basics/1"},
			{Key: "tour-flow", Title: "A Tour of Go: flow control", Minutes: 15, Kind: "do", Resource: "https://go.dev/tour/flowcontrol/1"},
			{Key: "tour-types", Title: "A Tour of Go: structs, slices and maps", Minutes: 20, Kind: "do", Resource: "https://go.dev/tour/moretypes/1"},
			{Key: "errors", Title: "Errors are values: if err != nil and wrapping with %w", Minutes: 15, Kind: "read", Resource: "https://go.dev/blog/go1.13-errors"},
			{Key: "interfaces", Title: "Interfaces: small and implicit", Minutes: 20, Kind: "do", Resource: "https://go.dev/tour/methods/9"},
			{Key: "testing", Title: "Table-driven tests with go test", Minutes: 20, Kind: "do", Resource: "https://go.dev/wiki/TableDrivenTests"},
			{Key: "concurrency", Title: "Goroutines and channels", Minutes: 20, Kind: "do", Resource: "https://go.dev/tour/concurrency/1"},
			{Key: "http", Title: "A JSON API with net/http only", Minutes: 20, Kind: "build", Resource: "https://pkg.go.dev/net/http"},
		},
		Fast: []stepSpec{
			{Key: "map", Title: "{from} → Go: the concept map (classes→structs, exceptions→errors)", Minutes: 15, Kind: "read", Resource: "https://go.dev/doc/effective_go"},
			{Key: "tour-types", Title: "A Tour of Go: structs, slices and maps", Minutes: 20, Kind: "do", Resource: "https://go.dev/tour/moretypes/1"},
			{Key: "errors", Title: "Errors are values: if err != nil and wrapping with %w", Minutes: 15, Kind: "read", Resource: "https://go.dev/blog/go1.13-errors"},
			{Key: "interfaces", Title: "Interfaces: small and implicit", Minutes: 20, Kind: "do", Resource: "https://go.dev/tour/methods/9"},
			{Key: "testing", Title: "Table-driven tests with go test", Minutes: 20, Kind: "do", Resource: "https://go.dev/wiki/TableDrivenTests"},
			{Key: "concurrency", Title: "Goroutines and channels", Minutes: 20, Kind: "do", Resource: "https://go.dev/tour/concurrency/1"},
			{Key: "http", Title: "Port a small {from} endpoint to net/http", Minutes: 20, Kind: "build", Resource: "https://pkg.go.dev/net/http"},
		},
	},
	"Docker": {
		Full: []stepSpec{
			{Key: "run", Title: "Run your first container", Minutes: 15, Kind: "do", Resource: "https://docs.docker.com/get-started/"},
			{Key: "dockerfile", Title: "Write a Dockerfile for a small app", Minutes: 20, Kind: "do"},
			{Key: "multistage", Title: "Multi-stage builds and image size", Minutes: 20, Kind: "read"},
			{Key: "compose", Title: "App plus database with Docker Compose", Minutes: 20, Kind: "build"},
		},
	},
	"Linux": {
		Full: []stepSpec{
			{Key: "shell", Title: "Get a Linux shell (WSL, a VM or docker run -it ubuntu)", Minutes: 15, Kind: "do"},
			{Key: "files", Title: "Files, permissions and the filesystem layout", Minutes: 20, Kind: "do"},
			{Key: "processes", Title: "Processes, signals and environment variables", Minutes: 20, Kind: "read"},
			{Key: "services", Title: "Services, logs and basic networking (systemctl, journalctl, ss)", Minutes: 20, Kind: "do"},
		},
	},
	"PostgreSQL": {
		Full: []stepSpec{
			{Key: "run", Title: "Run Postgres in Docker and connect with psql", Minutes: 15, Kind: "do"},
			{Key: "tutorial", Title: "The official Postgres tutorial, part 1", Minutes: 20, Kind: "read", Resource: "https://www.postgresql.org/docs/current/tutorial.html"},
			{Key: "index", Title: "Indexes and EXPLAIN ANALYZE", Minutes: 20, Kind: "do"},
			{Key: "app", Title: "Read and write Postgres from code", Minutes: 20, Kind: "build"},
		},
	},
}
