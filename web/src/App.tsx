import { Title } from "@solidjs/meta";
import { Loading } from "solid-js";
import { Router } from "./router";

export default function App() {
	return (
		<Router>
			{(props) => (
				<>
					<Title>butterfly</Title>
					<Loading fallback={<main>読み込み中</main>}>{props.children}</Loading>
				</>
			)}
		</Router>
	);
}
