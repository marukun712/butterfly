import { createSignal, Show } from "solid-js";
import * as api from "../api";
import { signCommit } from "../passkey";

export default function Build() {
	const [result, setResult] = createSignal("");
	const [message, setMessage] = createSignal("");

	function report(work: () => Promise<void>) {
		work().catch((error: unknown) => setMessage(String(error)));
	}

	function build() {
		report(async () => {
			setResult("");
			setMessage("署名しています");
			const prepared = await api.prepareBuild();
			const signature = await signCommit(prepared.unsigned);
			const published = await api.signBuild(prepared.buildId, signature);
			setResult(
				`rev ${published.rev} / commit ${published.commit} / ops ${published.ops} / seq ${published.seq}`,
			);
			setMessage("");
		});
	}

	return (
		<section>
			<h2>build</h2>
			<button type="button" onClick={build}>
				build して公開
			</button>
			<Show when={result() !== ""}>
				<pre>{result()}</pre>
			</Show>
			<Show when={message() !== ""}>
				<p>{message()}</p>
			</Show>
		</section>
	);
}
