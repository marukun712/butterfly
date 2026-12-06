import { z } from "zod";

const errorSchema = z.object({ error: z.string() });
const collectionsSchema = z.object({ collections: z.array(z.string()) });
const rkeysSchema = z.object({ rkeys: z.array(z.string()) });
const cidsSchema = z.object({ cids: z.array(z.string()) });

const blobSchema = z.object({
	blob: z.object({
		$type: z.string(),
		ref: z.object({ $link: z.string() }),
		mimeType: z.string(),
		size: z.number(),
	}),
});

const relaySchema = z.object({ url: z.string(), enabled: z.boolean() });
const relaysSchema = z.object({ relays: z.array(relaySchema) });

const preparedSchema = z.object({
	buildId: z.string(),
	unsigned: z.string(),
	rev: z.string(),
	records: z.number(),
});

const publishedSchema = z.object({
	commit: z.string(),
	rev: z.string(),
	ops: z.number(),
	seq: z.number(),
});

export type Relay = z.infer<typeof relaySchema>;
export type UploadedBlob = z.infer<typeof blobSchema>["blob"];

async function requestJSON<S extends z.ZodType>(
	schema: S,
	path: string,
	init?: RequestInit,
): Promise<z.output<S>> {
	const response = await fetch(path, init);
	const body: unknown = await response.json();
	if (!response.ok) {
		throw new Error(errorSchema.parse(body).error);
	}
	return schema.parse(body);
}

export async function listCollections(): Promise<string[]> {
	const body = await requestJSON(collectionsSchema, "/api/collections");
	return body.collections;
}

export async function listRecords(collection: string): Promise<string[]> {
	const body = await requestJSON(rkeysSchema, `/api/records/${collection}`);
	return body.rkeys;
}

export async function getRecord(
	collection: string,
	rkey: string,
): Promise<string> {
	const response = await fetch(`/api/records/${collection}/${rkey}`);
	const text = await response.text();
	if (!response.ok) {
		throw new Error(errorSchema.parse(JSON.parse(text)).error);
	}
	return text;
}

export async function putRecord(
	collection: string,
	rkey: string,
	json: string,
): Promise<void> {
	await requestJSON(z.unknown(), `/api/records/${collection}/${rkey}`, {
		method: "PUT",
		headers: { "Content-Type": "application/json" },
		body: json,
	});
}

export async function deleteRecord(
	collection: string,
	rkey: string,
): Promise<void> {
	await requestJSON(z.unknown(), `/api/records/${collection}/${rkey}`, {
		method: "DELETE",
	});
}

export async function listBlobs(): Promise<string[]> {
	const body = await requestJSON(cidsSchema, "/api/blobs");
	return body.cids;
}

export async function uploadBlob(file: File): Promise<UploadedBlob> {
	const body = await requestJSON(blobSchema, "/api/blobs", {
		method: "POST",
		headers: { "Content-Type": file.type || "application/octet-stream" },
		body: file,
	});
	return body.blob;
}

export async function listRelays(): Promise<Relay[]> {
	const body = await requestJSON(relaysSchema, "/api/relays");
	return body.relays;
}

export async function saveRelay(url: string, enabled: boolean): Promise<void> {
	await requestJSON(relaySchema, "/api/relays", {
		method: "POST",
		headers: { "Content-Type": "application/json" },
		body: JSON.stringify({ url, enabled }),
	});
}

export async function deleteRelay(url: string): Promise<void> {
	await requestJSON(z.unknown(), `/api/relays?url=${encodeURIComponent(url)}`, {
		method: "DELETE",
	});
}

export async function prepareBuild(): Promise<z.infer<typeof preparedSchema>> {
	return await requestJSON(preparedSchema, "/api/build/prepare", {
		method: "POST",
	});
}

export async function signBuild(
	buildId: string,
	signature: string,
): Promise<z.infer<typeof publishedSchema>> {
	return await requestJSON(publishedSchema, "/api/build/sign", {
		method: "POST",
		headers: { "Content-Type": "application/json" },
		body: JSON.stringify({ buildId, signature }),
	});
}
