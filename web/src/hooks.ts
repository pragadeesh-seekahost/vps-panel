import { useEffect, useState } from "react";
import { LiveSample } from "./api";

// useLiveSample subscribes to the panel's live metrics stream (Server-Sent
// Events). The browser reconnects by itself if the stream drops.
export function useLiveSample(): LiveSample | null {
  const [sample, setSample] = useState<LiveSample | null>(null);
  useEffect(() => {
    const es = new EventSource("/api/v1/metrics/live");
    const onSample = (e: MessageEvent<string>) => {
      try {
        setSample(JSON.parse(e.data) as LiveSample);
      } catch {
        // ignore malformed events
      }
    };
    es.addEventListener("sample", onSample as EventListener);
    es.addEventListener("end", () => es.close());
    return () => es.close();
  }, []);
  return sample;
}
