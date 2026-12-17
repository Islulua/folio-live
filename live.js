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
 let scheduled=false
 function remember(){
   scheduled=false
   const anchor=[...document.querySelectorAll('h1[id],h2[id],h3[id]')].reverse().find(e=>e.getBoundingClientRect().top<=60)
   parent.postMessage({folio:true,y:scrollY,id:anchor?.id,offset:anchor?.getBoundingClientRect().top},'*')
 }
 addEventListener('scroll',()=>{if(!scheduled){scheduled=true; requestAnimationFrame(remember)}},{passive:true})
 addEventListener('message',async({source,data})=>{
   if(source!==parent||!data?.restore)return
   await window.folioReady
   const el=data.id&&document.getElementById(data.id)
   scrollTo({top:el?scrollY+el.getBoundingClientRect().top-data.offset:data.y,behavior:'instant'})
 })
})()
</script>
