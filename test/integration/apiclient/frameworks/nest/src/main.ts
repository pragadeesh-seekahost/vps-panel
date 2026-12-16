import "reflect-metadata";
import { NestFactory } from "@nestjs/core";
import { AppModule } from "./app.module.js";

const app = await NestFactory.create(AppModule);
await app.listen(Number(process.env.PORT), "127.0.0.1");
console.log("nest listening on " + process.env.PORT);
