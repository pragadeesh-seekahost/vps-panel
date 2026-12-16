// Express does not serve public/: the panel's static folder setting makes Nginx send it.
const express = require("express");
const app = express();
app.get("/", (req, res) => res.send(`ci-express ${process.env.GREETING} ${process.version} proto=${req.get("x-forwarded-proto") || ""}`));
app.get("/api/sum", (req, res) => res.json({ sum: Number(req.query.a) + Number(req.query.b) }));
app.listen(process.env.PORT, "127.0.0.1", () => console.log("express listening on " + process.env.PORT));
