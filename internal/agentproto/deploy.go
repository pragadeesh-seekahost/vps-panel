package agentproto

const (
	OpDeployKey    = "deploy.key"
	OpDeployForget = "deploy.forget"
	OpDeployCheck  = "deploy.check"
	OpDeployFetch  = "deploy.fetch"
)

// DeployParams names a website and, for check and fetch, the repository branch it deploys from.
// Kind picks the folder the code goes into: app/ for an app, public/ for the rest.
type DeployParams struct {
	Slug   string `json:"slug"`
	Kind   string `json:"kind,omitempty"`
	Repo   string `json:"repo,omitempty"`
	Branch string `json:"branch,omitempty"`
}

type DeployKey struct {
	PublicKey string `json:"public_key"`
}

// DeployResult is what Git printed and, when it worked, the commit the branch points to.
type DeployResult struct {
	Output  string `json:"output"`
	Failed  bool   `json:"failed,omitempty"`
	Commit  string `json:"commit,omitempty"`
	Subject string `json:"subject,omitempty"`
}
