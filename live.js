<script>
(()=>{
 if(parent===window)return
 document.addEventListener('click',e=>{
   const a=e.target.closest?.('a[href]')
   if(!a||e.defaultPrevented||e.metaKey||e.ctrlKey||e.shiftKey||e.altKey||e.button!==0)return
   const url=new URL(a.href,location.href)
   if(url.origin!==location.origin||!url.pathname.startsWith('/docs/')||url.pathname===location.pathname||!/[.](html?|md|markdown)$/i.test(url.pathname))return
   e.preventDefault()
   parent.postMessage({folioLink:decodeURIComponent(url.pathname.slice(6)),fragment:url.hash},'*')
 })
 addEventListener('keydown',e=>{
   if((e.metaKey||e.ctrlKey)&&e.key.toLowerCase()==='k'){e.preventDefault();parent.postMessage({searchFolio:true},'*')}
 })
 let scheduled=false
 function remember(){
   scheduled=false
   const anchor=[...document.querySelectorAll('h1[id],h2[id],h3[id]')].reverse().find(e=>e.getBoundingClientRect().top<=60)
   parent.postMessage({folio:true,percent:100*(scrollY+innerHeight)/Math.max(1,document.documentElement.scrollHeight),y:scrollY,id:anchor?.id,offset:anchor?.getBoundingClientRect().top},'*')
 }
 addEventListener('scroll',()=>{if(!scheduled){scheduled=true; requestAnimationFrame(remember)}},{passive:true})
 addEventListener('message',async({source,data})=>{
   if(source!==parent||!data?.restore)return
   await window.folioReady
   const nodes=[...document.querySelectorAll('p,li,pre,h1,h2,h3,tr')].slice(0,5000)
   const old=new Set(data.previous||[])
   const hashes=nodes.map(n=>{
    let h=0;for(const ch of n.textContent)h=(Math.imul(h,31)+ch.codePointAt(0))|0
    if(old.size&&!old.has(h))n.animate?.([{backgroundColor:'#ebac5977'},{backgroundColor:'transparent'}],2200)
    return h
   })
   parent.postMessage({blocks:hashes},'*')
   if(data.tail){scrollTo(0,document.documentElement.scrollHeight);remember();return}
   if(!data.folio){remember();return}
   const el=data.id&&document.getElementById(data.id)
   scrollTo({top:el?scrollY+el.getBoundingClientRect().top-data.offset:data.y,behavior:'instant'});remember()
 })
})()
</script>
