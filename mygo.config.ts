import { defineConfig } from "mygo-cli";

export default defineConfig({
  name: "AudioSync",
  identifier: "com.audiosync.app",
  version: "0.2.4",
  devUrl: "http://localhost:5173",
  devCommand: "bun run dev:web",
  buildCommand: "bun run build:web",
  frontendDist: "dist",
  bindings: "src/mygo.ts",
  out: "build",
  updates: {
    publicKey: "IxIZ69uDDdWviYygtXsGHOdPxjyZeYX7OzSd1gMaFvk=",
    github: "PXR05/audiosync",
  },
});
