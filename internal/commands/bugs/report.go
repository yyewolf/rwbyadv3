package bugs

import (
	"fmt"
	"log/slog"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/yyewolf/rwbyadv3/internal/bugtracker"
	"github.com/yyewolf/rwbyadv3/internal/builder"
	"github.com/yyewolf/rwbyadv3/internal/deps"
)

const (
	reportName        = "report"
	reportDescription = "Report a bug or an issue with the bot"

	modalBugId   = "modal_report_bug"
	modalIssueId = "modal_report_issue"

	// publicNotice heads the form: the report becomes an issue on a public
	// repository.
	publicNotice = "Your report will be public on GitHub. Your name and Discord ID are not included, so leave out anything private."
)

type reportCommand struct {
	deps *deps.Deps
}

func ReportCommand(deps *deps.Deps) builder.Command {
	var cmd reportCommand

	cmd.deps = deps

	return builder.Command{
		Menu: "Bugs",
		Create: discord.SlashCommandCreate{
			Name:        reportName,
			Description: reportDescription,
			// subcommands for bugs and issues
			Options: []discord.ApplicationCommandOption{
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "bug",
					Description: "Report a bug",
				},
				&discord.ApplicationCommandOptionSubCommand{
					Name:        "issue",
					Description: "Report an issue",
				},
			},
		},
		Register: func(r handler.Router) {
			r.Command("/report/bug", cmd.HandleCommand("bug"))
			r.Command("/report/issue", cmd.HandleCommand("issue"))
			r.Modal("/"+modalBugId, cmd.HandleResponse("bug"))
			r.Modal("/"+modalIssueId, cmd.HandleResponse("issue"))
		},
	}
}

func (cmd *reportCommand) HandleCommand(reportType string) handler.CommandHandler {
	return func(event *handler.CommandEvent) error {
		return event.Modal(reportForm(reportType))
	}
}

func reportForm(reportType string) discord.ModalCreate {
	return discord.NewModalCreate("modal_report_"+reportType, "Report a new "+reportType).
		AddComponents(discord.NewTextDisplay(publicNotice)).
		AddLabel("Title", discord.NewShortTextInput("title").WithRequired(true)).
		AddLabel("Description", discord.NewParagraphTextInput("description").WithRequired(true))
}

// issueTitle names the kind of report and nothing about who sent it: the
// issue is public.
func issueTitle(reportType, title string) string {
	return fmt.Sprintf("New %s: %s", reportType, title)
}

func (cmd *reportCommand) HandleResponse(reportType string) handler.ModalHandler {
	return func(event *handler.ModalEvent) error {
		form := event.Data

		reportType := string(form.CustomID[13:])
		reportTitle := form.Text("title")
		reportDescription := form.Text("description")

		issue, err := cmd.deps.Github.NewGithubIssue(bugtracker.NewIssueParams{
			Title:       issueTitle(reportType, reportTitle),
			Description: reportDescription,
		})
		if err != nil {
			slog.Error("Failed to create issue", "user_id", event.User().ID, "err", err)
			return event.CreateMessage(
				discord.NewMessageCreate().
					WithContent("Failed to create the bug report.").
					WithEphemeral(true),
			)
		}

		// Only the bot's own log ties the issue to its author, to follow up on
		// a report or on abuse.
		slog.Info("report filed", "user_id", event.User().ID, "issue", issue.GetNumber())

		return event.CreateMessage(
			discord.NewMessageCreate().
				WithEmbeds(
					discord.NewEmbed().
						WithTitle("Reported "+reportType).
						WithDescriptionf(
							"Thank you for the report.\n"+
								"Your report can be seen [here](%s)\n"+
								"You can complement your issue by logging in and completing it.",
							issue.GetHTMLURL(),
						).
						WithEmbedFooter(cmd.deps.Footer()).
						WithColor(cmd.deps.Config.App.BotColor),
				),
		)
	}
}
