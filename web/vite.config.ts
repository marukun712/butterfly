import solid from "@solidjs/vite-plugin";
import { fileRoutes } from "filesystem-routing/vite";
import { defineConfig } from "vite";

export default defineConfig({
	plugins: [
		solid({ start: true, extensions: [".jsx", ".tsx"], diagnostics: true }),
		fileRoutes({ types: true }),
	],
	server: {
		port: 3000,
		proxy: {
			"/api": "http://127.0.0.1:8081",
		},
	},
	build: {
		target: "esnext",
		assetsInlineLimit: 0,
	},
});
