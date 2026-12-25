package env

// Mode is the environment the bot runs in, read from MODE.
type Mode string

const (
	Unset   Mode = "unset"
	Dev     Mode = "dev"
	Prod    Mode = "prod"
	Preprod Mode = "preprod"
)
