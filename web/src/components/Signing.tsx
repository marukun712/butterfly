import { createSignal, Show } from "solid-js";
import { publicMultikey, registerPasskey } from "../passkey";

export default function Signing() {
	const [name, setName] = createSignal("butterfly");
	const [multikey, setMultikey] = createSignal("");
	const [message, setMessage] = createSignal("");

	function report(work: () => Promise<void>) {
		work().catch((error: unknown) => setMessage(String(error)));
	}

	function register() {
		report(async () => {
			await registerPasskey(name());
			setMessage("パスキーを登録しました");
		});
	}

	function showPublicKey() {
		report(async () => {
			setMultikey(await publicMultikey());
			setMessage("");
		});
	}

	return (
		<section>
			<h2>署名鍵</h2>
			<label>
				パスキーの名前
				<input
					type="text"
					value={name()}
					onInput={(event) => setName(event.currentTarget.value)}
				/>
			</label>
			<button type="button" onClick={register}>
				パスキーを登録
			</button>
			<button type="button" onClick={showPublicKey}>
				公開鍵を表示
			</button>
			<Show when={multikey() !== ""}>
				<p>DID Document の publicKeyMultibase に設定する値</p>
				<pre>{multikey()}</pre>
			</Show>
			<Show when={message() !== ""}>
				<p>{message()}</p>
			</Show>
		</section>
	);
}
