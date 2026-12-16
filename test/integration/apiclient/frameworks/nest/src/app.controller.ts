import { Controller, Get, Query } from "@nestjs/common";

@Controller()
export class AppController {
  @Get()
  index(): string {
    return `ci-nest ${process.env.GREETING} ${process.version}`;
  }

  @Get("sum")
  sum(@Query("a") a: string, @Query("b") b: string): { sum: number } {
    return { sum: Number(a) + Number(b) };
  }
}
