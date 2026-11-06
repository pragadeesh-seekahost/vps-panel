import type { Article } from "../types";

export const files: Article[] = [
  {
    id: "files-basics",
    title: "The file manager",
    category: "Files",
    summary:
      "Browse, create, rename and organise a website's files in your browser.",
    keywords: [
      "file manager",
      "files",
      "folders",
      "browse",
      "public folder",
      "public_html",
      "document root",
      "where are my files",
    ],
    body: [
      {
        p: "Open a website and go to the **Files** tab. You start in the site's home folder.",
      },
      {
        list: [
          "**public** holds the files visitors see (like `public_html` on other hosts). Put your website here.",
          "**logs** holds the site's access and error logs.",
          "Click a folder to open it; use **Home** or the path at the top to go back.",
          "Use **File** and **Folder** to create new ones.",
          "Tick files to select them, then use **Copy**, **Move**, **Delete**, **Compress** or **Download zip**.",
          "The **More actions** menu on each row offers rename, download, permissions and more.",
        ],
      },
      {
        tip: "The file manager works as the website's own user, so it can never touch another website's files.",
      },
    ],
    related: ["files-upload", "files-edit", "sftp-connect"],
  },
  {
    id: "files-upload",
    title: "Upload files",
    category: "Files",
    summary: "Upload files or a whole website as a zip, then extract it.",
    keywords: [
      "upload",
      "upload website",
      "drag and drop",
      "zip upload",
      "move site",
      "transfer files",
      "put files",
    ],
    body: [
      {
        steps: [
          "Open the folder you want (usually **public**).",
          "Choose **Upload**, or drag files from your computer onto the page.",
          "Wait for the progress bar. Files with the same name are not replaced.",
        ],
      },
      { h: "Uploading a whole website" },
      {
        steps: [
          "On your computer, put the website's files in a `.zip` file.",
          "Upload the zip into **public**.",
          "Choose **Extract here** from the zip's menu.",
          "Delete the zip afterwards.",
        ],
      },
      {
        tip: "One upload can be up to 4 GB. For thousands of files, SFTP (FileZilla or WinSCP) is usually faster.",
      },
    ],
    related: ["files-zip", "sftp-connect"],
  },
  {
    id: "files-zip",
    title: "Zip and unzip files",
    category: "Files",
    summary:
      "Compress files into a zip, extract archives, or download a folder as a zip.",
    keywords: [
      "zip",
      "unzip",
      "extract",
      "compress",
      "archive",
      "tar",
      "tar.gz",
      "download folder",
    ],
    body: [
      {
        list: [
          "**Extract**: choose **Extract here** on a `.zip` or `.tar.gz` file. Its files appear in the current folder.",
          "**Compress**: select files or folders, choose **Compress**, and give the archive a name.",
          "**Download a folder**: select it and choose **Download zip**.",
        ],
      },
      {
        tip: "Archives are checked while extracting, so a damaged or malicious archive cannot write outside the site's folder.",
      },
    ],
    related: ["files-upload"],
  },
  {
    id: "files-edit",
    title: "Edit a file in the browser",
    category: "Files",
    summary:
      "Change text files such as .htaccess-style configs, PHP or HTML with the built-in editor.",
    keywords: [
      "edit file",
      "editor",
      "code editor",
      "wp-config",
      "change file",
      "html",
      "php file",
      "css",
    ],
    body: [
      {
        steps: [
          "Click a text file (or choose **Edit** in its menu).",
          "Make your changes. The editor highlights code and can search.",
          "Choose **Save**.",
        ],
      },
      {
        p: "If you close the editor with unsaved changes, the panel asks before throwing them away. If someone else changed the file while you were editing, the panel warns you instead of overwriting their work.",
      },
      {
        warn: "Editing `wp-config.php` or other configuration files can take a site down if there is a typo. Copy the file first.",
      },
    ],
    related: ["files-basics"],
  },
  {
    id: "files-permissions",
    title: "File permissions",
    category: "Files",
    summary: "What permissions mean, and the safe values for websites.",
    keywords: [
      "permissions",
      "chmod",
      "755",
      "644",
      "777",
      "forbidden",
      "403",
      "read write",
      "owner",
    ],
    body: [
      {
        p: "Permissions say who may read, change or run a file. Choose **Permissions** in a file's menu to change them.",
      },
      {
        list: [
          "Folders: `755` (or `750`). Files: `644` (or `640`).",
          "The owner is the website's own user; the web server reads files through the site's group.",
          "Never use `777`. It lets anything on the server change the file, and the security score flags it.",
        ],
      },
      {
        tip: 'Visitors see "403 Forbidden" when the web server cannot read a file; restoring `644` usually fixes it.',
      },
    ],
    related: ["files-basics", "security-score"],
  },
  {
    id: "files-delete",
    title: "Copy, move and delete files",
    category: "Files",
    summary: "Organise files and remove ones you no longer need.",
    keywords: [
      "delete file",
      "remove file",
      "move file",
      "copy file",
      "rename",
      "trash",
      "undo delete",
    ],
    body: [
      {
        list: [
          "Select files, then choose **Copy** or **Move** and pick the folder.",
          "Choose **Rename** in a file's menu to rename it.",
          "Select files and choose **Delete**. Folders are deleted with everything inside.",
        ],
      },
      {
        warn: "Deleting cannot be undone from the file manager. If you delete something by mistake, restore it from a backup (the website's **Backups** tab).",
      },
    ],
    related: ["restore-files"],
  },
];
