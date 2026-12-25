import type { Article } from "../types";

export const deploy: Article[] = [
  {
    id: "git-deploy",
    title: "Deploy a website from Git",
    category: "Websites",
    summary:
      "Connect a GitHub, GitLab or other Git repository, and put its code on the website by hand or on every push.",
    keywords: [
      "git",
      "github",
      "gitlab",
      "bitbucket",
      "deploy",
      "push",
      "repository",
      "repo",
      "branch",
      "deploy key",
      "ci",
      "auto deploy",
    ],
    body: [
      {
        p: "The **Deploy** tab puts the code from a branch of your Git repository on the website, then installs its packages. Push your changes, and the website gets them.",
      },
      { h: "Connect a repository" },
      {
        steps: [
          "Open the website and go to the **Deploy** tab.",
          "In **Repository**, paste the repository's address. For a public repository the https address works, such as `https://github.com/you/shop.git`.",
          "For a private repository, use its SSH address, such as `git@github.com:you/shop.git`, and add the **Deploy key** shown to the repository. On GitHub: the repository's **Settings**, then **Deploy keys**, then **Add deploy key**. Read access is enough.",
          "In **Branch**, type the branch to deploy, such as `main`.",
          "Leave **Deploy automatically** on to deploy each new push, or turn it off to deploy only when you choose **Deploy now**.",
          "Choose **Connect and deploy**. The panel checks it can reach the branch first; if not, it says why and nothing changes.",
        ],
      },
      { h: "What a deploy does" },
      {
        list: [
          "It gets the branch's latest code into the website's code folder: `app` for a Node.js or Python app, `public` for any other site.",
          "Files the repository has are made to match it. Files it doesn't have, like uploads or a `.env` file, are left alone.",
          "Then it installs the packages: npm (and `npm run build` when package.json has one) or pip, then restarts the app. A PHP site gets `composer install` when the code has a composer.json.",
          "Automatic deploys check the branch every 2 minutes. A new commit is deployed once; if it fails, it is not tried again until the next push.",
        ],
      },
      {
        p: "**Deploys** lists every deploy with the commit, who started it and how it ended. **View log** shows each step's output. When a deploy fails, the website keeps running whatever the failed step left; fix the code, push, and deploy again.",
      },
      {
        tip: "Keep passwords and keys out of the repository. Put them in the app's variables on the **App** tab, or in a `.env` file on the server that the repository doesn't have.",
      },
      {
        p: "**Disconnect** stops deploys and deletes the website's deploy key; the code on the website and the list of deploys stay.",
      },
    ],
    related: ["app-deps", "app-env", "web-folder"],
  },
];
