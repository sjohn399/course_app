// I know, I know. This is terrible. A result of having to deliver the MVP very soon.
// The forum page swaps the entire body with its result and autofocus puts the cursor
// of the search bar at the start of the text. 
let inputElement = document.getElementById('forum-search-input');

if (inputElement != undefined) {
	inputElement.focus();
	inputElement.setSelectionRange(inputElement.value.length, inputElement.value.length)
}
