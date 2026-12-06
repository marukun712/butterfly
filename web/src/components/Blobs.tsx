import { createSignal, For, onSettled, Show } from "solid-js";
import * as api from "../api";

export default function Blobs() {
	const [cids, setCids] = createSignal<string[]>([]);
	const [uploaded, setUploaded] = createSignal("");
	const [message, setMessage] = createSignal("");

	function report(work: () => Promise<void>) {
		work().catch((error: unknown) => setMessage(String(error)));
	}

	function upload(file: File) {
		report(async () => {
			const blob = await api.uploadBlob(file);
			setUploaded(JSON.stringify(blob, null, 2));
			setCids(await api.listBlobs());
		});
	}

	onSettled(() => {
		report(async () => {
			setCids(await api.listBlobs());
		});
	});

	return (
		<section>
			<h2>Blob</h2>
			<label>
				アップロード
				<input
					type="file"
					onChange={(event) => {
						const file = event.currentTarget.files?.[0];
						if (file !== undefined) {
							upload(file);
						}
					}}
				/>
			</label>
			<Show when={uploaded() !== ""}>
				<pre>{uploaded()}</pre>
			</Show>
			<ul>
				<For each={cids()} fallback={<li>Blob がありません</li>}>
					{(cid) => <li>{cid}</li>}
				</For>
			</ul>
			<Show when={message() !== ""}>
				<p>{message()}</p>
			</Show>
		</section>
	);
}
