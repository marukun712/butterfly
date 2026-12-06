import { formatMultikey, P256_JWT_ALG, P256Keypair } from "@atproto/crypto";
import { mapHashToField } from "@noble/curves/abstract/modular";
import { p256 } from "@noble/curves/nist.js";
import {
	fromString as ui8FromString,
	toString as ui8ToString,
} from "uint8arrays";

const PRF_SALT = new TextEncoder().encode("butterfly/signing-key");
const HKDF_SALT = new Uint8Array(32);
const HKDF_INFO = new TextEncoder().encode("butterfly signing key");
const HKDF_BITS = 384;

function randomBytes(size: number): Uint8Array<ArrayBuffer> {
	return crypto.getRandomValues(new Uint8Array(new ArrayBuffer(size)));
}

function toUint8Array(source: BufferSource): Uint8Array<ArrayBuffer> {
	if (source instanceof ArrayBuffer) {
		return new Uint8Array(source);
	}
	const bytes = new Uint8Array(new ArrayBuffer(source.byteLength));
	bytes.set(
		new Uint8Array(source.buffer, source.byteOffset, source.byteLength),
	);
	return bytes;
}

export async function registerPasskey(name: string): Promise<void> {
	const credential = await navigator.credentials.create({
		publicKey: {
			rp: { name: "butterfly" },
			user: {
				id: randomBytes(16),
				name,
				displayName: name,
			},
			challenge: randomBytes(32),
			pubKeyCredParams: [{ type: "public-key", alg: -7 }],
			authenticatorSelection: {
				residentKey: "required",
				userVerification: "required",
			},
			extensions: { prf: {} },
		},
	});
	if (!(credential instanceof PublicKeyCredential)) {
		throw new Error("パスキーを登録できませんでした");
	}
}

async function prfSecret(): Promise<Uint8Array<ArrayBuffer>> {
	const credential = await navigator.credentials.get({
		publicKey: {
			challenge: randomBytes(32),
			userVerification: "required",
			extensions: { prf: { eval: { first: PRF_SALT } } },
		},
	});
	if (!(credential instanceof PublicKeyCredential)) {
		throw new Error("パスキーを取得できませんでした");
	}
	const results = credential.getClientExtensionResults().prf?.results;
	if (results === undefined) {
		throw new Error("このパスキーは PRF 拡張に対応していません");
	}
	return toUint8Array(results.first);
}

async function signingKeypair(): Promise<P256Keypair> {
	const secret = await prfSecret();
	const base = await crypto.subtle.importKey("raw", secret, "HKDF", false, [
		"deriveBits",
	]);
	const derived = await crypto.subtle.deriveBits(
		{ name: "HKDF", hash: "SHA-256", salt: HKDF_SALT, info: HKDF_INFO },
		base,
		HKDF_BITS,
	);
	const privateKey = mapHashToField(
		new Uint8Array(derived),
		p256.Point.CURVE().n,
	);
	return await P256Keypair.import(privateKey);
}

export async function publicMultikey(): Promise<string> {
	const keypair = await signingKeypair();
	return formatMultikey(P256_JWT_ALG, keypair.publicKeyBytes());
}

export async function signCommit(unsigned: string): Promise<string> {
	const keypair = await signingKeypair();
	const signature = await keypair.sign(ui8FromString(unsigned, "base64pad"));
	return ui8ToString(signature, "base64pad");
}
