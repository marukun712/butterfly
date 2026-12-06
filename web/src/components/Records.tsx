import { createSignal, For, onSettled, Show } from "solid-js";
import * as api from "../api";

export default function Records() {
	const [collections, setCollections] = createSignal<string[]>([]);
	const [rkeys, setRkeys] = createSignal<string[]>([]);
	const [collection, setCollection] = createSignal("");
	const [rkey, setRkey] = createSignal("");
	const [json, setJson] = createSignal("");
	const [message, setMessage] = createSignal("");

	function report(work: () => Promise<void>) {
		work().catch((error: unknown) => setMessage(String(error)));
	}

	async function reload(name: string) {
		setCollections(await api.listCollections());
		setRkeys(name === "" ? [] : await api.listRecords(name));
	}

	function openCollection(name: string) {
		report(async () => {
			setCollection(name);
			setRkey("");
			setJson("");
			setRkeys(await api.listRecords(name));
		});
	}

	function openRecord(key: string) {
		report(async () => {
			setRkey(key);
			setJson(await api.getRecord(collection(), key));
		});
	}

	function save() {
		report(async () => {
			await api.putRecord(collection(), rkey(), json());
			setMessage(`保存しました ${collection()}/${rkey()}`);
			await reload(collection());
		});
	}

	function remove() {
		report(async () => {
			await api.deleteRecord(collection(), rkey());
			setMessage(`削除しました ${collection()}/${rkey()}`);
			setRkey("");
			setJson("");
			await reload(collection());
		});
	}

	onSettled(() => {
		report(() => reload(""));
	});

	return (
		<section>
			<h2>Record</h2>
			<p>Collection</p>
			<For each={collections()} fallback={<p>Collection がありません</p>}>
				{(name) => (
					<button type="button" onClick={() => openCollection(name)}>
						{name}
					</button>
				)}
			</For>
			<Show when={rkeys().length > 0}>
				<p>Record</p>
				<For each={rkeys()}>
					{(key) => (
						<button type="button" onClick={() => openRecord(key)}>
							{key}
						</button>
					)}
				</For>
			</Show>
			<label>
				Collection (NSID)
				<input
					type="text"
					value={collection()}
					onInput={(event) => setCollection(event.currentTarget.value)}
				/>
			</label>
			<label>
				rkey
				<input
					type="text"
					value={rkey()}
					onInput={(event) => setRkey(event.currentTarget.value)}
				/>
			</label>
			<label>
				JSON
				<textarea
					rows={12}
					value={json()}
					onInput={(event) => setJson(event.currentTarget.value)}
				/>
			</label>
			<button type="button" onClick={save}>
				保存
			</button>
			<button type="button" onClick={remove}>
				削除
			</button>
			<Show when={message() !== ""}>
				<p>{message()}</p>
			</Show>
		</section>
	);
}
