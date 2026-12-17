import type { Article } from "../types";

export const apps: Article[] = [
  {
    id: "app-create",
    title: "Run a Node.js or Python app",
    category: "Websites",
    admin: true,
    summary: "Add a website that runs your own Node.js or Python program, kept running by the server.",
    keywords: [
      "node",
      "nodejs",
      "node.js",
      "express",
      "next.js",
      "python",
      "flask",
      "django",
      "fastapi",
      "gunicorn",
      "uvicorn",
      "app",
      "npm",
      "javascript",
    ],
    body: [
      {
        p: "A **Node.js app** or **Python app** website runs your own program instead of PHP. The server starts it, restarts it if it crashes, and sends your domain's visitors to it. HTTPS works the same as for any other site.",
      },
      {
        steps: [
          "Open [Websites](/sites) and choose **Add site**.",
          "Enter the domain and choose **Node.js app** or **Python app** as the site type. Pick the Node.js or Python version (Node.js 24 and Python 3.13 are safe choices).",
          "Choose **Create**. The panel downloads that Node.js or Python if needed and starts a small example app, so the domain shows a page straight away.",
          "Upload your own code into the **app** folder with [Files](#files-upload) or [SFTP](#sftp-connect), replacing the example.",
          "On the **App** tab, set the **Start command** (for example `npm start` or `gunicorn -b 127.0.0.1:$PORT app:app`), then **Install dependencies**.",
        ],
      },
      {
        warn: "Your app must listen on the port in the `PORT` variable, on 127.0.0.1. The panel shows the port on the App tab. If the app listens somewhere else, visitors see a 502 error.",
      },
      {
        tip: "Python apps get their own virtual environment in `app/.venv`; packages you install there do not affect other sites.",
      },
    ],
    related: ["app-manage", "app-env", "app-deps", "app-troubleshoot"],
  },
  {
    id: "app-manage",
    title: "Start, stop or restart an app",
    category: "Websites",
    summary: "See whether your app is running, how much memory it uses, and control it.",
    keywords: [
      "start app",
      "stop app",
      "restart app",
      "crashed",
      "running",
      "memory limit",
      "node restart",
      "python restart",
      "node version",
      "python version",
    ],
    body: [
      {
        p: "Open the website and go to the **App** tab. The top card shows if the app is **Running**, **Starting**, **Crashed** or **Stopped**, how long it has been running and how much memory it uses.",
      },
      {
        list: [
          "**Restart** stops the app and starts it again, for example after you uploaded new code.",
          "**Stop** stops the app and keeps it stopped, even after the server restarts. Visitors see a 502 error until you start it.",
          "**Start** starts a stopped app.",
        ],
      },
      {
        p: "Under **Settings** you can change the Node.js or Python version, the memory limit and the start command. **Save and restart** applies them. When you change the Python version, the panel makes the virtual environment again and installs the packages from `requirements.txt` for the new version.",
      },
      {
        warn: "An app on a version that no longer gets security fixes, such as Node.js 20, shows a warning under the version. Choose a newer version and save; test your app on it first if you can.",
      },
      {
        tip: "If the app uses more memory than its limit, the server restarts it. Raise the limit if this happens often.",
      },
    ],
    related: ["app-troubleshoot", "app-env"],
  },
  {
    id: "app-env",
    title: "Set environment variables for an app",
    category: "Websites",
    summary: "Give your app settings such as database passwords and API keys without putting them in your code.",
    keywords: ["environment variables", "env", ".env", "api key", "secret", "config", "process.env", "os.environ"],
    body: [
      {
        p: 'Environment variables are named settings your app reads while it runs, such as `DATABASE_PASSWORD`. In Node.js you read them with `process.env.NAME`, in Python with `os.environ["NAME"]`.',
      },
      {
        steps: [
          "Open the website, go to the **App** tab and find **Environment variables**.",
          "Choose **Add variable**, enter the name (letters, digits and _) and the value.",
          "Choose **Save and restart**. The app restarts and can read the new values.",
        ],
      },
      {
        tip: "The values are stored encrypted, and only people who may change the website can see them. `PORT`, `HOST` and `HOME` are set by the panel and cannot be changed.",
      },
      {
        p: "Only the running app gets these variables, not commands you run in the [Terminal](#terminal-website) or as cron jobs. If such a command needs the same settings, for example `python manage.py migrate`, keep them in a `.env` file in the app folder and let your app read it (python-dotenv, django-environ, or `node --env-file=.env`).",
      },
    ],
    related: ["app-manage", "db-create"],
  },
  {
    id: "app-deps",
    title: "Install an app's packages (npm or pip)",
    category: "Websites",
    summary: "Install the packages listed in package.json or requirements.txt.",
    keywords: [
      "npm install",
      "npm run build",
      "build",
      "pip install",
      "package.json",
      "requirements.txt",
      "node_modules",
      "dependencies",
      "packages",
      "modules",
      "mysqlclient",
      "pymysql",
    ],
    body: [
      {
        p: "Your app usually needs packages: Node.js apps list them in `package.json`, Python apps in `requirements.txt`. Both files belong in the **app** folder.",
      },
      {
        steps: [
          "Open the website and go to the **App** tab.",
          "Under **Dependencies**, choose **Install dependencies**.",
          "Wait for it to finish. The output of npm or pip is shown under **Details**, and the app restarts with the new packages.",
        ],
      },
      {
        p: "For a Node.js app, the panel then runs `npm run build` if `package.json` has a `build` script, as Next.js, Nuxt and NestJS apps do. The build sees the app's environment variables, so values such as `NEXT_PUBLIC_…` are built in. Install again after you change them.",
      },
      {
        p: "Do this again whenever you change `package.json`, `requirements.txt` or the app's code that needs a build. If the install or the build fails, the output says why, often a misspelled package name or a version that does not exist.",
      },
      {
        tip: "You can also run `npm` or `pip` yourself in the website's [Terminal](#terminal-website). For Python, the virtual environment is in `app/.venv`.",
      },
      {
        p: "**MySQL or MariaDB from Python:** use the `PyMySQL` package. `mysqlclient` has to be compiled, and the server has no compiler for it, so installing it fails. For Django, add `PyMySQL` to `requirements.txt` and put `import pymysql; pymysql.install_as_MySQLdb()` at the top of `settings.py`. For PostgreSQL, use `psycopg[binary]`.",
      },
    ],
    related: ["app-create", "app-troubleshoot"],
  },
  {
    id: "app-static",
    title: "Let the web server send an app's static files",
    category: "Websites",
    summary: "Serve CSS, JavaScript, images and uploads straight from a folder, without the app.",
    keywords: [
      "static files",
      "collectstatic",
      "static_root",
      "media",
      "assets",
      "css not loading",
      "django static",
      "whitenoise",
    ],
    body: [
      {
        p: "An app can send its own CSS, JavaScript and images, but the web server does it much faster. Django, for example, does not send them at all once `DEBUG` is off.",
      },
      {
        steps: [
          'Put the files in a folder inside the app folder. For Django, set `STATIC_ROOT = BASE_DIR / "staticfiles"` and run `python manage.py collectstatic` in the [Terminal](#terminal-website).',
          "On the **App** tab, under **Static files**, choose **Add static folder**.",
          "Enter the web address with a slash at both ends, such as `/static/`, and the folder, such as `staticfiles`. Add `/media/` and `media` for uploaded files too.",
          "Choose **Save and restart**.",
        ],
      },
      {
        list: [
          "Every file in the folder can be downloaded, so keep secrets elsewhere. Hidden files (names starting with a dot) are never sent.",
          "Run `collectstatic` again after you change the files; the web server sends what is in the folder.",
          "If the folder does not exist, those addresses show “not found”.",
        ],
      },
    ],
    related: ["app-create", "app-deps"],
  },
  {
    id: "app-troubleshoot",
    title: "My Node.js or Python app shows an error or 502",
    category: "Troubleshooting",
    summary: "Find out why an app has crashed or does not answer.",
    keywords: [
      "502",
      "bad gateway",
      "app crashed",
      "app not working",
      "cannot find module",
      "module not found",
      "command not found",
      "log",
    ],
    body: [
      {
        p: "A **502 Bad Gateway** page means the app is not running, or not listening on its port. The **Log** card on the **App** tab shows what the app printed, including errors.",
      },
      {
        list: [
          "**Cannot find module** or **ModuleNotFoundError**: the packages are not installed. Choose **Install dependencies**.",
          "**command not found** (for example `gunicorn`): the program is not in `requirements.txt` or `package.json`. Add it and install dependencies again.",
          "**EADDRINUSE** or nothing happens: the app listens on the wrong port. Use the `PORT` variable, for example `app.listen(process.env.PORT)`.",
          "**Stopped**: someone stopped the app. Choose **Start**.",
          "It keeps restarting with no error: the memory limit may be too small. Raise it under **Settings**.",
        ],
      },
    ],
    related: ["app-deps", "app-manage"],
  },
];
