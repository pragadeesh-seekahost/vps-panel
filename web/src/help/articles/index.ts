import { apps } from "./apps";
import { data } from "./data";
import { deploy } from "./deploy";
import { files } from "./files";
import { operate } from "./operate";
import { protect } from "./protect";
import { start } from "./start";
import { troubleshoot } from "./troubleshoot";
import { websites } from "./websites";
import { wordpress } from "./wordpress";
import type { Article } from "../types";

export const allArticles: Article[] = [
  ...start,
  ...websites,
  ...apps,
  ...deploy,
  ...wordpress,
  ...files,
  ...data,
  ...protect,
  ...operate,
  ...troubleshoot,
];
