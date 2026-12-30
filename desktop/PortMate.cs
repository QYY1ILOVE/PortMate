using System;
using System.Diagnostics;
using System.Drawing;
using System.IO;
using System.Linq;
using System.Text;
using System.Web.Script.Serialization;
using System.Windows.Forms;

class GamePort{
    public string Key,Name,Proto,Address,Hint;
    public int Port,PID;
    public bool New,Allowed;
}
class Reply{
    public string mode,info,until,entry,error;
    public int count,failed;
    public GamePort[] rows;
    public string[] ips;
}
class Engine : IDisposable {
    Process core;
    string path;
    JavaScriptSerializer json=new JavaScriptSerializer();
    public Engine(){
        var name="PortMate-"+Guid.NewGuid().ToString("N")+".exe";
        try{
            FileStream file;
            path=Path.Combine(Path.GetTempPath(),name);
            try{file=new FileStream(path,FileMode.CreateNew,FileAccess.Write,FileShare.None);}
            catch(UnauthorizedAccessException){
                path=Path.Combine(Application.StartupPath,name);
                file=new FileStream(path,FileMode.CreateNew,FileAccess.Write,FileShare.None);
            }
            using(var output=file)
            using(var input=typeof(Engine).Assembly.GetManifestResourceStream("core"))
                input.CopyTo(output);
            core=Process.Start(new ProcessStartInfo(path,"--desktop"){
                UseShellExecute=false,CreateNoWindow=true,RedirectStandardInput=true,
                RedirectStandardOutput=true,StandardOutputEncoding=Encoding.UTF8
            });
        }catch{Dispose();throw;}
    }
    public Reply Call(string op,GamePort game=null,string ip=null,string invitation=null,int port=0){
        var body=json.Serialize(new{Op=op,Key=game==null?"":game.Key,IP=ip,Invite=invitation,Port=port});
        var bytes=Encoding.UTF8.GetBytes(body+"\n");
        var stream=core.StandardInput.BaseStream;
        stream.Write(bytes,0,bytes.Length);stream.Flush();
        var line=core.StandardOutput.ReadLine();
        if(line==null)throw new IOException("联机服务已停止，请重新打开程序。");
        var d=json.Deserialize<Reply>(line);
        if(d.error!=null)throw new Exception(d.error);
        return d;
    }
    public void Dispose(){
        if(core!=null){
            try{core.StandardInput.Close();if(!core.WaitForExit(1600))core.Kill();}catch{}
            core.Dispose();
        }
        try{File.Delete(path);}catch(IOException){}catch(UnauthorizedAccessException){}
    }
}
class PortMate:Form{
    readonly Engine core;
    readonly Timer pulse=new Timer{Interval=3000};
    readonly Panel page=new Panel{Bounds=new Rectangle(32,84,840,510)};
    readonly Color bg=Art.Hex("F4F7FC");
    Label network,stats,notice;
    string[] ips=new string[0];
    GamePort selected;
    bool live,waiting;
    Action refresh;
    int ticks;
    static Font F(int size,bool bold=false){
        return new Font("Microsoft YaHei UI",size,bold?FontStyle.Bold:FontStyle.Regular,GraphicsUnit.Pixel);
    }
    Label L(Control p,string text,int x,int y,int w,int h,int size=15,string color="182744",bool bold=false){
        var label=new Label{Text=text,Font=F(size,bold),AutoEllipsis=true,BackColor=Color.Transparent,ForeColor=Art.Hex(color),
            TextAlign=ContentAlignment.MiddleLeft,UseMnemonic=false,Bounds=new Rectangle(x,y,w,h)};
        p.Controls.Add(label);return label;
    }
    void Safe(Action fn){
        try{fn();}catch(Exception ex){MessageBox.Show(this,ex.Message,"PortMate · 操作提示",MessageBoxButtons.OK,MessageBoxIcon.Information);}
    }
    ActionButton B(Control p,string text,int x,int y,int w,Action click,bool primary=false,int h=44){
        var b=new ActionButton{Text=text,Font=F(15,true),Bounds=new Rectangle(x,y,w,h),Primary=primary};
        b.Click+=(s,e)=>Safe(click);p.Controls.Add(b);return b;
    }
    Surface Card(int x,int y,int w,int h){
        var s=new Surface{Bounds=new Rectangle(x,y,w,h)};page.Controls.Add(s);return s;
    }
    void Clear(){
        waiting=false;refresh=null;stats=null;
        while(page.Controls.Count>0)page.Controls[0].Dispose();
    }
    void Heading(string title,string sub){
        Clear();
        L(page,title,0,0,695,40,26,"182744",true);
        L(page,sub,0,43,745,26,14,"5C6C86");
        B(page,"返回首页",724,3,116,Home);
    }
    PortMate(Engine engine){
        core=engine;
        Text="PortMate   ·   游戏联机助手";
        StartPosition=FormStartPosition.CenterScreen;
        BackColor=bg;ClientSize=new Size(904,637);MaximizeBox=false;
        FormBorderStyle=FormBorderStyle.FixedSingle;AutoScaleMode=AutoScaleMode.None;
        Icon=Icon.ExtractAssociatedIcon(Application.ExecutablePath);
        var logo=new PictureBox{Image=Icon.ToBitmap(),SizeMode=PictureBoxSizeMode.Zoom,Bounds=new Rectangle(33,23,36,36)};
        Controls.Add(logo);Controls.Add(page);
        L(this,"PortMate",78,16,142,46,25,"182744",true);
        network=L(this,"正在检查网络",310,22,441,36,14,"416182");
        network.TextAlign=ContentAlignment.MiddleRight;
        B(this,"使用帮助",766,20,106,HelpPage,false,40);
        L(this,"PortMate   /   0.2  Alpha      ·      Windows",32,595,355,28,12,"687895");
        var footer=L(this,"不使用中继    ·    不修改防火墙",477,595,395,28,12,"687895");
        footer.TextAlign=ContentAlignment.MiddleRight;
        FormClosing+=(s,e)=>{if(live && !ConfirmStop())e.Cancel=true;};
        pulse.Tick+=(s,e)=>{
            try{
                var d=core.Call("status");
                if(live){
                    if(d.mode==null){live=false;Home();notice.Text="会话已结束。请检查游戏是否仍在开房，或重新创建邀请。";}
                    else UpdateStats(d);
                }else if(waiting && refresh!=null)refresh();
                else if(++ticks%5==0)Network(core.Call("scan"));
            }catch(Exception ex){pulse.Stop();MessageBox.Show("与联机核心通信失败。请重新启动。\n"+ex.Message);}
        };
        Home();pulse.Start();
    }
    void Network(Reply d){
        ips=d.ips??new string[0];
        network.Text=ips.Length>0?"●   已检测到 IPv6   ·   入站待验证":"●   未检测到公网 IPv6   ·   可检测端口";
        network.ForeColor=Art.Hex(ips.Length>0?"087961":"985514");
    }
    void Home(){
        Clear();
        var hero=Card(0,0,840,160);hero.Banner=true;
        L(hero,"一起开一局",30,23,390,55,34,"FFFFFF",true);
        L(hero,"选好游戏，复制邀请，就能和好友联机。",32,84,460,32,16,"E2E9FF");
        var a=Card(0,180,410,225);
        var b=Card(430,180,410,225);
        L(a,"01    /    我是房主",24,16,345,30,14,"2358E9",true);
        L(a,"创建房间",24,53,360,39,24,"182744",true);
        L(a,"跟着提示开房，自动查找游戏端口。",24,98,371,30,15,"566781");
        B(a,"开始检测    →",24,153,362,()=>Detect(false),true,48);
        L(b,"02    /    我是玩家",24,16,345,30,14,"087961",true);
        L(b,"加入好友",24,53,360,39,24,"182744",true);
        L(b,"粘贴好友私发的邀请，获取游戏连接地址。",24,98,375,30,15,"566781");
        B(b,"粘贴邀请    →",24,153,362,Join,false,48);
        var tool=Card(0,425,840,76);
        notice=L(tool,"已经在游戏里开好房间？可以直接查看正在使用的端口。",22,14,630,46,14,"415374");
        B(tool,"查看全部端口",660,16,158,()=>Detect(true));
        Network(core.Call("scan"));
    }
    void Detect(bool all){
        var first=core.Call(all?"reset":"before");Network(first);
        Heading(all?"选择游戏端口":"现在去游戏里创建房间",all?"请核对游戏进程。UDP 仅支持识别，无法创建邀请。":"已记录当前端口。开房后回到这里，每 3 秒自动检查一次新增端口。");
        var card=Card(0,86,840,346);
        var query=new TextBox{Bounds=new Rectangle(115,22,262,32),Font=F(16)};
        L(card,"搜索进程",20,16,92,36,14,"51627C");card.Controls.Add(query);
        B(card,"刷新",391,14,88,()=>refresh());
        B(card,all?"重新检测":"查看全部端口",491,14,155,()=>Detect(!all));
        var count=L(card,"",653,15,166,40,14,"637594");count.TextAlign=ContentAlignment.MiddleRight;
        var table=new ListView{Bounds=new Rectangle(18,72,804,248),View=View.Details,FullRowSelect=true,HideSelection=false,
            MultiSelect=false,BorderStyle=BorderStyle.None,Font=F(15),ForeColor=Art.Hex("243655"),HeaderStyle=ColumnHeaderStyle.Nonclickable};
        table.Columns.Add("游戏 / 进程",248);table.Columns.Add("端口",100);table.Columns.Add("协议",85);
        table.Columns.Add("进程 ID",102);table.Columns.Add("识别线索",224);
        card.Controls.Add(table);
        var empty=L(card,"",30,135,780,88,16,"5C6C86");empty.TextAlign=ContentAlignment.MiddleCenter;empty.BringToFront();
        var help=L(page,"选择一条属于游戏的 TCP 记录。",2,445,598,49,14,"586985");
        var next=B(page,"确认游戏    →",644,447,196,Confirm,true,48);next.Enabled=false;
        Action selection=()=>{
            selected=table.SelectedItems.Count==0?null:(GamePort)table.SelectedItems[0].Tag;
            next.Enabled=selected!=null && selected.Allowed;
            help.Text=selected==null?"只选确定属于游戏的端口，避免共享其他服务。":
                selected.Allowed?selected.Name+"   ·   TCP "+selected.Port+"   ·   "+selected.Address:
                selected.Proto=="UDP"?"这是 UDP 端口，当前版本仅支持 TCP 联机。":"此地址或端口不支持共享。";
        };
        table.SelectedIndexChanged+=(s,e)=>selection();
        GamePort[] rows=first.rows??new GamePort[0];
        Action render=()=>{
            string key=selected==null?null:selected.Key;
            table.BeginUpdate();table.Items.Clear();
            foreach(var p in rows){
                if(!all&&!p.New)continue;
                if((p.Name+" "+p.Port+" "+p.PID+" "+p.Hint+" "+p.Proto).IndexOf(query.Text.Trim(),StringComparison.OrdinalIgnoreCase)<0)continue;
                string tag=p.Hint!=""?p.Hint:p.New?"开房后新增":"请核对进程";
                var item=new ListViewItem(new[]{p.Name,p.Port.ToString(),p.Proto,p.PID.ToString(),tag}){Tag=p};
                if(!p.Allowed)item.ForeColor=Art.Hex("818CA2");
                else if(p.Hint!="")item.ForeColor=Art.Hex("086D59");
                table.Items.Add(item);
                if(key==p.Key)item.Selected=true;
            }
            table.EndUpdate();selection();table.Visible=table.Items.Count!=0;
            empty.Visible=table.Items.Count==0;
            empty.Text=query.Text!=""?"没有匹配结果，请调整搜索词。":all?"没有找到端口，请打开游戏后刷新。":"等待游戏开房…\n如果游戏已开房，试试「查看全部端口」。";
            count.Text=table.Items.Count+" 项   ·   "+DateTime.Now.ToString("HH:mm:ss");
        };
        refresh=()=>{
            var d=core.Call("scan");Network(d);
            var found=d.rows??new GamePort[0];
            if(!rows.Select(p=>p.Key).SequenceEqual(found.Select(p=>p.Key))){rows=found;render();}
            else count.Text=table.Items.Count+" 项   ·   "+DateTime.Now.ToString("HH:mm:ss");
        };
        query.TextChanged+=(s,e)=>render();render();waiting=!all;
    }
    void Confirm(){
        var game=selected;if(game==null)return;
        Network(core.Call("scan"));
        Heading("确认分享的游戏","只有点击「创建邀请」后，才会开始对外监听。");
        var c=Card(0,85,840,324);
        L(c,game.Name,25,20,777,42,22,"182744",true);
        L(c,"TCP   /   "+game.Port+"       ·       进程 ID   "+game.PID,26,63,730,33,15,"596D8B");
        L(c,"房主 IPv6 地址",25,113,740,30,15,"243655",true);
        var box=new ComboBox{Bounds=new Rectangle(28,153,778,38),DropDownStyle=ComboBoxStyle.DropDownList,Font=F(17)};
        c.Controls.Add(box);box.Items.AddRange(ips);if(ips.Length>0)box.SelectedIndex=0;
        L(c,ips.Length==0?"未找到全球单播 IPv6 地址。可尝试连接手机热点，再点击「检查网络」。":"请核对游戏进程。只向可信好友发送邀请，任何持有邀请的人都可以连接该服务。",25,202,785,59,15,"965515");
        L(c,"房主需允许 IPv6 入站。请保持防火墙开启。",25,267,780,34,14,"586985");
        B(page,"检查网络",0,445,145,()=>{selected=game;Confirm();});
        B(page,"创建邀请",630,445,210,()=>Session(core.Call("host",game,box.Text)),true,48).Enabled=ips.Length>0;
    }
    void Join(){
        Heading("加入好友","粘贴好友发来的完整邀请。请核对来源，邀请应以 PM1- 开头。");
        var c=Card(0,85,840,328);
        L(c,"房间邀请",24,20,300,40,17,"182744",true);
        var code=new TextBox{Multiline=true,MaxLength=512,Font=F(16),Bounds=new Rectangle(27,80,785,99)};
        c.Controls.Add(code);B(c,"从剪贴板粘贴",633,16,179,()=>code.Text=Clipboard.GetText().Trim());
        L(c,"游戏内连接端口",24,196,246,38,15,"182744",true);
        var port=new NumericUpDown{Minimum=1024,Maximum=65535,Value=7777,Bounds=new Rectangle(28,240,168,36),Font=F(17)};
        c.Controls.Add(port);
        L(c,"泰拉瑞亚可保留 7777。如果端口被占用，换一个空闲端口。",214,232,592,48,14,"596D8B");
        B(page,"启动本地连接",618,444,222,()=>Session(core.Call("join",null,null,code.Text.Trim(),(int)port.Value)),true,48);
        code.Select();
    }
    void Session(Reply d){
        Clear();live=true;bool host=d.mode=="host";
        L(page,host?"房间已创建":"现在回到游戏，通过 IP 加入",0,0,838,55,26,"182744",true);
        var c=Card(0,80,840,310);
        L(c,host?"把邀请私发给好友":"游戏内填写以下地址和端口",26,18,783,42,20,"182744",true);
        var info=new TextBox{Text=d.info,ReadOnly=true,Multiline=true,Bounds=new Rectangle(29,78,780,82),Font=F(host?16:23),BackColor=Color.White};
        c.Controls.Add(info);
        var copy=B(c,host?"复制邀请":"复制 IP 地址",27,178,196,()=>{Clipboard.SetText(host?d.info:"127.0.0.1");},true);
        copy.Click+=(s,e)=>copy.Text="已复制";
        L(c,host?"公网入口  "+d.entry:"启动转发后，游戏发起连接时才会验证邀请并尝试连接房主。",25,236,790,56,14,"586985");
        stats=L(page,"",0,405,608,91,15,"335784");UpdateStats(d);
        B(page,"结束会话",650,428,188,()=>{if(ConfirmStop()){core.Call("stop");live=false;Home();}});
    }
    void UpdateStats(Reply d){
        stats.Text="TLS 1.3    ·    "+d.count+" 条连接    ·    "+d.until+" 到期"+
            (d.failed>0?"\n连接失败 "+d.failed+" 次，请核对邀请、游戏状态和 IPv6 入站。":"");
    }
    bool ConfirmStop(){
        return MessageBox.Show(this,"当前连接将断开，确定结束会话吗？","PortMate",MessageBoxButtons.YesNo,MessageBoxIcon.Question)==DialogResult.Yes;
    }
    void HelpPage(){
        MessageBox.Show(this,"房主\n在游戏主菜单选择「开始检测」，再切回游戏开房。选中新增的游戏进程，确认端口，复制邀请私发给好友。\n\n玩家\n选择「加入好友」，粘贴邀请。在游戏里通过 IP 加入，填写 127.0.0.1 和界面显示的本地端口。\n\n连不上？\n双方需要 IPv6 网络，房主需要能接收入站连接。试试交换房主或切换手机热点。请勿关闭防火墙。\n\n仅支持单端口 TCP，不转发 UDP 或局域网广播。房间最长 4 小时。", "PortMate  ·  使用帮助");
    }
    [STAThread]
    static void Main(string[] args){
        Application.EnableVisualStyles();Application.SetCompatibleTextRenderingDefault(false);
        try{
            using(var engine=new Engine())
            using(var form=new PortMate(engine)){
                if(args.Length==1 && args[0]=="--preview"){
                    form.ShowInTaskbar=false;form.StartPosition=FormStartPosition.Manual;
                    form.Location=new Point(-15000,-15000);form.Show();
                    var fixture=new System.Net.Sockets.TcpListener(System.Net.IPAddress.Loopback,0);
                    for(int i=0;i<5;i++){
                        if(i==1)form.Detect(false);
                        if(i==2)form.Join();
                        if(i==3){
                            form.Detect(false);fixture.Start();form.refresh();
                            int port=((System.Net.IPEndPoint)fixture.LocalEndpoint).Port;
                            var table=form.page.Controls.OfType<Surface>().Single().Controls.OfType<ListView>().Single();
                            var item=table.Items.Cast<ListViewItem>().Single(v=>((GamePort)v.Tag).Port==port&&((GamePort)v.Tag).Proto=="TCP");
                            item.Selected=true;
                            if(form.selected==null||!form.selected.Allowed)throw new Exception("Selection failed");
                        }
                        if(i==4)form.Confirm();
                        form.Refresh();
                        using(var bmp=new Bitmap(form.Width,form.Height)){
                            form.DrawToBitmap(bmp,new Rectangle(0,0,form.Width,form.Height));
                            bmp.Save("dist/view"+i+".png",System.Drawing.Imaging.ImageFormat.Png);
                        }
                    }
                    fixture.Stop();
                    return;
                }
                Application.Run(form);
            }
        }catch(Exception e){
            if(args.Length>0){File.WriteAllText("dist/preview-error.txt",e.ToString());Environment.ExitCode=1;}
            else MessageBox.Show(e.Message,"PortMate 无法启动");
        }
    }
}
