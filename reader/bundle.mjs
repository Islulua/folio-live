import {readFileSync,writeFileSync,readdirSync,mkdirSync} from 'node:fs';
import {gzipSync} from 'node:zlib';
const paths={
 'highlight':'@highlightjs/cdn-assets/highlight.min.js',
 'mermaid':'mermaid/dist/mermaid.min.js',
 'tex':'katex/dist/katex.min.js',
 'math':'katex/dist/contrib/auto-render.min.js'
}
mkdirSync('dist',{recursive:true})
for(const [name,path] of Object.entries(paths)){
 writeFileSync('dist/'+name+'.js.gz',gzipSync(readFileSync('node_modules/'+path),{level:9}))
}
let notices=''
for(const [path,meta] of Object.entries(JSON.parse(readFileSync('package-lock.json')).packages)){
 if(!path)continue
 const license=readdirSync(path).find(n=>/^licen[sc]e(\.(md|txt))?$/i.test(n))
 if(!license) console.warn('Check notice:',path,meta.license)
 notices+='\n'+path.split('node_modules/').pop()+' '+meta.version+' ('+meta.license+')\n'+(license?readFileSync(path+'/'+license,'utf8'):readFileSync(path+'/README.md','utf8').split('(The MIT License)').pop())+'\n'
}
writeFileSync('NOTICE.txt',notices)
