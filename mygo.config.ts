import { defineConfig } from "mygo-cli";

export default defineConfig({
  name: "AudioSync",
  identifier: "com.audiosync.app",
  version: "0.2.5",
  devUrl: "http://localhost:5173",
  devCommand: "bun run dev:web",
  buildCommand: "bun run build:web && bun run build:cli",
  frontendDist: "dist",
  bindings: "src/mygo.ts",
  out: "build",
  updates: {
    publicKey: "IxIZ69uDDdWviYygtXsGHOdPxjyZeYX7OzSd1gMaFvk=",
    github: "PXR05/audiosync",
  },
  linux: {
    command: "audiosync",
  },
  windows: {
    installerInclude: "packaging/windows/installer.nsh",
  },
});
