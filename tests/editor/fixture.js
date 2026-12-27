import {EditorState} from 'prosemirror-state';
import {EditorView} from 'prosemirror-view';
import {schema} from 'prosemirror-schema-basic';
window.makeEditor=()=>{document.querySelector('#mount').replaceChildren();window.view=new EditorView(document.querySelector('#mount'),{state:EditorState.create({schema}),attributes:{'aria-label':'Message',role:'textbox'}});window.view.focus()};
window.readEditor=()=>({html:window.view.dom.innerHTML,inner:window.view.dom.innerText,text:window.view.state.doc.textBetween(0,window.view.state.doc.content.size,'\n','\n'),json:window.view.state.doc.toJSON()});
